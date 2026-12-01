package credentials

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestTargetEncodingRoundTrip(t *testing.T) {
	prefix := "aios-test-prefix"
	cases := []Key{
		{Site: Xiaohongshu, Account: "default", Kind: Password},
		{Site: Xiaohongshu, Account: "", Kind: Password},
		{Site: Jimeng, Account: " spaced ", Kind: Username},
		{Site: Jimeng, Account: "用户😀:with/slashes", Kind: Password},
	}
	for _, want := range cases {
		encoded, err := encodeTarget(prefix, want)
		if err != nil {
			t.Fatalf("encodeTarget(%+v) unexpected error: %v", want, err)
		}
		got, ok := decodeTarget(prefix, encoded)
		if !ok || got != want {
			t.Fatalf("decodeTarget(%q) = (%+v, %v), want (%+v, true)", encoded, got, ok, want)
		}
		if _, ok := decodeTarget("other-prefix", encoded); ok {
			t.Fatalf("foreign prefix matched target %q", encoded)
		}
	}
	for _, bad := range []Key{
		{Site: "unknown", Account: "default", Kind: Password},
		{Site: Jimeng, Account: "default", Kind: "token"},
		{Site: "", Account: "default", Kind: Password},
	} {
		if _, err := encodeTarget(prefix, bad); !errors.Is(err, ErrFailed) {
			t.Fatalf("encodeTarget(%+v) err = %v, want ErrFailed", bad, err)
		}
	}
}

func TestFileStoreCRUDAndEdgeCases(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "store.json")
	store := NewFileStoreWithPrefix(path, "aios-file-test")
	exerciseStoreContract(t, store, store)

	// Corrupted JSON must map to ErrData.
	corruptPath := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte("{not-json"), 0600); err != nil {
		t.Fatal(err)
	}
	corrupt := NewFileStore(corruptPath)
	if _, err := corrupt.Read(context.Background(), Key{Site: Jimeng, Account: "default", Kind: Password}); !errors.Is(err, ErrData) {
		t.Fatalf("corrupted file err = %v, want ErrData", err)
	}

	// Empty path must map to ErrUnavailable.
	if _, err := NewFileStore("").Exists(context.Background(), Key{Site: Jimeng, Account: "default", Kind: Password}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("empty path err = %v, want ErrUnavailable", err)
	}

	// Concurrent operations on distinct accounts must not corrupt the JSON file.
	concPath := filepath.Join(dir, "concurrent.json")
	conc := NewFileStoreWithPrefix(concPath, "aios-conc")
	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for i := 0; i < 8; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := context.Background()
			k := Key{Site: Xiaohongshu, Account: fmt.Sprintf("acct-%d", i), Kind: Password}
			want := fmt.Sprintf("secret-%d", i)
			if err := conc.Replace(ctx, k, want); err != nil {
				errCh <- err
				return
			}
			val, err := conc.Read(ctx, k)
			if err != nil {
				errCh <- err
				return
			}
			if !val.Present || val.Text != want {
				errCh <- fmt.Errorf("account %d got %+v, want %q", i, val, want)
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
	listed, err := conc.List(context.Background())
	if err != nil || len(listed) != 8 {
		t.Fatalf("concurrent List = (%d, %v), want 8 entries", len(listed), err)
	}
}

func TestPlatformStoreCRUDAndCleanup(t *testing.T) {
	// Verify SystemStore selects a real platform implementation on supported OSes.
	sys := SystemStore()
	if sys == nil {
		t.Fatal("SystemStore returned nil")
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		if _, isUnavailable := sys.(unavailable); isUnavailable {
			t.Fatalf("SystemStore returned unavailable on supported platform %s", runtime.GOOS)
		}
	}

	prefix := fmt.Sprintf("aios-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	store, lister, ok := newPlatformTestStore(prefix)
	if !ok {
		t.Skipf("no direct native store test hook on %s (FileStore already tested above)", runtime.GOOS)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		keys, err := lister.List(ctx)
		if err != nil {
			t.Errorf("cleanup List(%s) failed: %v", prefix, err)
			return
		}
		for _, k := range keys {
			if _, delErr := store.Delete(ctx, k); delErr != nil {
				t.Errorf("cleanup Delete(%+v) failed: %v", k, delErr)
			}
		}
		remaining, err := lister.List(ctx)
		if err != nil || len(remaining) != 0 {
			t.Errorf("test credentials leaked in OS store under %s: remaining=%+v err=%v", prefix, remaining, err)
		}
	})
	exerciseStoreContract(t, store, lister)
}

func exerciseStoreContract(t *testing.T, store Store, lister keyLister) {
	t.Helper()
	ctx := context.Background()

	kPass := Key{Site: Xiaohongshu, Account: "default", Kind: Password}
	kUser := Key{Site: Xiaohongshu, Account: "default", Kind: Username}
	kEmptyAcct := Key{Site: Jimeng, Account: "", Kind: Password}
	kUnicode := Key{Site: Jimeng, Account: "用户😀 spaced ", Kind: Password}
	kEmptyVal := Key{Site: Jimeng, Account: "empty-secret", Kind: Username}

	// Clean up every key we touch even on early failure.
	t.Cleanup(func() {
		for _, k := range []Key{kPass, kUser, kEmptyAcct, kUnicode, kEmptyVal} {
			_, _ = store.Delete(context.Background(), k)
		}
	})

	// 1. Not-found behavior on fresh store.
	if exists, err := store.Exists(ctx, kPass); err != nil || exists {
		t.Fatalf("fresh Exists = (%v, %v), want (false, nil)", exists, err)
	}
	if val, err := store.Read(ctx, kPass); err != nil || val.Present || val.Text != "" {
		t.Fatalf("fresh Read = (%+v, %v), want empty non-present", val, err)
	}
	if deleted, err := store.Delete(ctx, kPass); err != nil || deleted {
		t.Fatalf("fresh Delete = (%v, %v), want (false, nil)", deleted, err)
	}
	if listed, err := lister.List(ctx); err != nil || len(listed) != 0 {
		t.Fatalf("fresh List = (%+v, %v), want empty", listed, err)
	}

	// 2. Set / Exists / Read including Python Strip and BOM preservation.
	if err := store.Replace(ctx, kPass, "\u001c\u0085 secret-'\\\"-<&> \u001f"); err != nil {
		t.Fatalf("Replace(kPass) failed: %v", err)
	}
	if err := store.Replace(ctx, kUser, "\ufeff用户<>&\ufeff"); err != nil {
		t.Fatalf("Replace(kUser) failed: %v", err)
	}
	if err := store.Replace(ctx, kEmptyAcct, "empty-account-secret"); err != nil {
		t.Fatalf("Replace(kEmptyAcct) failed: %v", err)
	}
	if err := store.Replace(ctx, kUnicode, "unicode-pass"); err != nil {
		t.Fatalf("Replace(kUnicode) failed: %v", err)
	}
	if err := store.Replace(ctx, kEmptyVal, ""); err != nil {
		t.Fatalf("Replace(kEmptyVal) failed: %v", err)
	}

	if exists, err := store.Exists(ctx, kPass); err != nil || !exists {
		t.Fatalf("Exists(kPass) = (%v, %v), want (true, nil)", exists, err)
	}
	if val, err := store.Read(ctx, kPass); err != nil || !val.Present || val.Text != "secret-'\\\"-<&>" {
		t.Fatalf("Read(kPass) = (%+v, %v), want stripped secret", val, err)
	}
	if val, err := store.Read(ctx, kUser); err != nil || !val.Present || val.Text != "\ufeff用户<>&\ufeff" {
		t.Fatalf("Read(kUser) = (%+v, %v), want BOM preserved", val, err)
	}
	if val, err := store.Read(ctx, kEmptyAcct); err != nil || !val.Present || val.Text != "empty-account-secret" {
		t.Fatalf("Read(kEmptyAcct) = (%+v, %v)", val, err)
	}
	if val, err := store.Read(ctx, kUnicode); err != nil || !val.Present || val.Text != "unicode-pass" {
		t.Fatalf("Read(kUnicode) = (%+v, %v)", val, err)
	}
	if val, err := store.Read(ctx, kEmptyVal); err != nil || !val.Present || val.Text != "" {
		t.Fatalf("Read(kEmptyVal) = (%+v, %v), want Present=true empty string", val, err)
	}

	// 3. Overwrite existing key.
	if err := store.Replace(ctx, kPass, "updated-secret-v2"); err != nil {
		t.Fatalf("overwrite Replace(kPass) failed: %v", err)
	}
	if val, err := store.Read(ctx, kPass); err != nil || !val.Present || val.Text != "updated-secret-v2" {
		t.Fatalf("Read after overwrite = (%+v, %v)", val, err)
	}

	// 4. List returns exact set sorted deterministically.
	wantList := []Key{kEmptyAcct, kUnicode, kEmptyVal, kPass, kUser}
	sortKeys(wantList)
	gotList, err := lister.List(ctx)
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if !reflect.DeepEqual(gotList, wantList) {
		t.Fatalf("List = %+v, want %+v", gotList, wantList)
	}

	// 5. Delete removes only target key and is idempotent.
	if deleted, err := store.Delete(ctx, kPass); err != nil || !deleted {
		t.Fatalf("Delete(kPass) = (%v, %v), want (true, nil)", deleted, err)
	}
	if deleted, err := store.Delete(ctx, kPass); err != nil || deleted {
		t.Fatalf("second Delete(kPass) = (%v, %v), want (false, nil)", deleted, err)
	}
	if exists, err := store.Exists(ctx, kPass); err != nil || exists {
		t.Fatalf("Exists after Delete = (%v, %v), want (false, nil)", exists, err)
	}
	if val, err := store.Read(ctx, kPass); err != nil || val.Present {
		t.Fatalf("Read after Delete = (%+v, %v), want Present=false", val, err)
	}
	// Sibling username key must be untouched.
	if val, err := store.Read(ctx, kUser); err != nil || !val.Present {
		t.Fatalf("sibling kUser affected by kPass delete: (%+v, %v)", val, err)
	}

	// 6. Invalid key rejection.
	badKey := Key{Site: "unsupported", Account: "default", Kind: Password}
	if err := store.Replace(ctx, badKey, "x"); !errors.Is(err, ErrFailed) {
		t.Fatalf("Replace(badKey) err = %v, want ErrFailed", err)
	}
	if _, err := store.Read(ctx, badKey); !errors.Is(err, ErrFailed) {
		t.Fatalf("Read(badKey) err = %v, want ErrFailed", err)
	}

	// 7. Context cancellation.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.Read(canceled, kUser); !errors.Is(err, context.Canceled) {
		t.Fatalf("Read(canceled) err = %v, want context.Canceled", err)
	}
	if err := store.Replace(canceled, kUser, "x"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Replace(canceled) err = %v, want context.Canceled", err)
	}
	if _, err := store.Delete(canceled, kUser); !errors.Is(err, context.Canceled) {
		t.Fatalf("Delete(canceled) err = %v, want context.Canceled", err)
	}
	if _, err := lister.List(canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("List(canceled) err = %v, want context.Canceled", err)
	}
}
