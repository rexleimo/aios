//go:build !windows

package clients

import (
	"fmt"
	"os"
	"reflect"
	"strconv"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func executableAccess(file string, info os.FileInfo) error {
	if info.Mode().Perm()&0111 == 0 {
		return &os.PathError{Op: "access", Path: file, Err: os.ErrPermission}
	}
	return nil
}
func userID() string { return strconv.Itoa(os.Getuid()) }
func fileIdentity(_ string, info os.FileInfo) (*v.Value, error) {
	stat := reflect.Indirect(reflect.ValueOf(info.Sys()))
	read := func(name string) string {
		value := stat.FieldByName(name)
		if !value.IsValid() {
			return ""
		}
		return fmt.Sprint(value.Interface())
	}
	ctime := stat.FieldByName("Ctim")
	if !ctime.IsValid() {
		ctime = stat.FieldByName("Ctimespec")
	}
	nanos := info.ModTime().UnixNano()
	if ctime.IsValid() {
		nanos = ctime.FieldByName("Sec").Int()*1e9 + ctime.FieldByName("Nsec").Int()
	}
	return object(field("dev", str(read("Dev"))), field("ino", str(read("Ino"))), field("size", str(fmt.Sprint(info.Size()))), field("mode", str(read("Mode"))), field("mtimeMs", str(milliseconds(info.ModTime().UnixNano()))), field("ctimeMs", str(milliseconds(nanos)))), nil
}
