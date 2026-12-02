package integrity_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDeferredFrozenCurrentMembers(t *testing.T) {
	foreign := exec.Command(os.Args[0], deferredFixtureArg, "foreign", t.TempDir())
	if err := foreign.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = foreign.Process.Kill(); _ = foreign.Wait() })
	foreignWitness := deferredOpen(t, uint32(foreign.Process.Pid))
	job, history, live, _, _ := deferredRoot(t, "active")
	if len(history) != 1 || len(live) != 32 {
		t.Fatal("actual active/historical inventory incomplete", len(history), len(live))
	}
	witnesses := make([]windows.Handle, len(live))
	for n, identity := range live {
		witnesses[n] = deferredOpen(t, identity.PID)
		actual, err := deferredIdentify(witnesses[n])
		if err != nil || actual != identity {
			t.Fatal("live original identity changed", err)
		}
		if state, err := windows.WaitForSingleObject(witnesses[n], 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
			t.Fatal("original descendant not active before freeze", state, err)
		}
	}
	if err := job.Join(); err != nil {
		t.Fatal("original frozen inventory Join failed", err)
	}
	for n, witness := range witnesses {
		if state, err := windows.WaitForSingleObject(witness, 0); err != nil || state != windows.WAIT_OBJECT_0 {
			t.Fatal("current original descendant did not signal", state, err)
		}
		actual, err := deferredIdentify(witness)
		if err != nil || actual != live[n] {
			t.Fatal("current original identity changed across Join", err)
		}
	}
	if state, err := windows.WaitForSingleObject(foreignWitness, 0); err != nil || state != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("foreign sentinel changed", state, err)
	}
	//32live descendants exceed the native query's small initial capacity; a
	//partial result cannot satisfy the required33original held identities.
	deferredProof(t, job, 34, 33, 1)
}

func TestCurrentInventoryQueryAuxiliaryBounds(t *testing.T) {
	// Auxiliary query-boundary tests compile unchanged production files in an
	// owned Temp package. Injected query bytes are never native ownership proof.
	source, err := filepath.Abs("../../supervisor")
	if err != nil {
		t.Fatal(err)
	}
	module, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	target := filepath.Join(root, "supervisor")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		raw, err := os.ReadFile(filepath.Join(module, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".go" || len(name) >= 8 && name[len(name)-8:] == "_test.go" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(target, "query_aux_windows_test.go"), []byte(currentQueryAuxSource), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("go", "test", "-json", "-count=1", "-run", "^TestAuxCurrentJobPIDQuery$", "./supervisor")
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("auxiliary native-query boundary unit checks failed: %v\n%s", err, output)
	}
	t.Logf("auxiliary query bytes/errors only, not native ownership proof:\n%s", output)
}

const currentQueryAuxSource = `package supervisor
import("errors";"strings";"testing";"unsafe";"golang.org/x/sys/windows")
func TestAuxCurrentJobPIDQuery(t *testing.T){
 width:=uint32(unsafe.Sizeof(uintptr(0)))
 fill:=func(buffer []uintptr,assigned uint32,ids []uintptr)uint32{
  header:=(*[2]uint32)(unsafe.Pointer(&buffer[0]));header[0],header[1]=assigned,uint32(len(ids))
  copy(buffer[8/width:],ids)
  return 8+uint32(len(ids))*width
 }
 t.Run("actual-operation-error-stays-fatal",func(t *testing.T){
  _,err:=currentJobPIDs(0,func(windows.Handle,[]uintptr)(uint32,error){return 0,windows.ERROR_ACCESS_DENIED})
  if !errors.Is(err,windows.ERROR_ACCESS_DENIED){t.Fatal(err)}
 })
 for _,name:=range []string{"more-data","success-with-partial-list"}{t.Run(name,func(t *testing.T){
  calls:=0
  ids,err:=currentJobPIDs(0,func(_ windows.Handle,buffer []uintptr)(uint32,error){
   calls++
   if calls==1{n:=fill(buffer,33,[]uintptr{11});if name=="more-data"{return n,windows.ERROR_MORE_DATA};return n,nil}
   if uint32(len(buffer))*width<8+33*width{t.Fatal("current PID buffer did not grow")}
   values:=make([]uintptr,33);for n:=range values{values[n]=uintptr(n+11)};return fill(buffer,33,values),nil
  })
  if err!=nil||calls!=2||len(ids)!=33||ids[32]!=43{t.Fatal(ids,calls,err)}
 })}
 for _,name:=range []string{"assigned-less-than-count","count-beyond-capacity","zero-pid","duplicate-pid","wide-pid","short-return","long-return"}{t.Run(name,func(t *testing.T){
  _,err:=currentJobPIDs(0,func(_ windows.Handle,buffer []uintptr)(uint32,error){
   n:=fill(buffer,1,[]uintptr{11})
   header:=(*[2]uint32)(unsafe.Pointer(&buffer[0]))
   switch name{
   case "assigned-less-than-count":header[0]=0
   case "count-beyond-capacity":header[0],header[1]=999,999
   case "zero-pid":n=fill(buffer,1,[]uintptr{0})
   case "duplicate-pid":n=fill(buffer,2,[]uintptr{11,11})
   case "wide-pid":bad:=uint64(1)<<32;n=fill(buffer,1,[]uintptr{uintptr(bad)})
   case "short-return":n=4
   case "long-return":n=uint32(len(buffer))*width+1
   };return n,nil
  })
  if err==nil{t.Fatal("malformed native result accepted",name)}
 })}
 t.Run("untrusted-required-capacity-cannot-allocate-gigabytes",func(t *testing.T){
  calls:=0
  _,err:=currentJobPIDs(0,func(_ windows.Handle,buffer []uintptr)(uint32,error){
   calls++;header:=(*[2]uint32)(unsafe.Pointer(&buffer[0]));header[0],header[1]=^uint32(0),0;return 0,windows.ERROR_MORE_DATA
  })
  if err==nil||!strings.Contains(err.Error(),"capacity")||calls!=1{t.Fatal(calls,err)}
 })
 t.Run("empty-current-native-list",func(t *testing.T){
  ids,err:=currentJobPIDs(0,func(_ windows.Handle,buffer []uintptr)(uint32,error){return fill(buffer,0,nil),nil})
  if err!=nil||len(ids)!=0{t.Fatal(ids,err)}
 })
}
`
