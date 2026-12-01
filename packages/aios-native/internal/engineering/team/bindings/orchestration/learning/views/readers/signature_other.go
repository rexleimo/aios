//go:build !windows

package readers

import (
	"os"
	"reflect"
)

func changeTime(_ *os.File, info os.FileInfo) int64 {
	value := reflect.ValueOf(info.Sys())
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() == reflect.Struct {
		for _, name := range []string{"Ctim", "Ctimespec"} {
			stamp := value.FieldByName(name)
			if stamp.Kind() == reflect.Struct {
				seconds, nanos := stamp.FieldByName("Sec"), stamp.FieldByName("Nsec")
				if seconds.IsValid() && nanos.IsValid() {
					return seconds.Int()*1e9 + nanos.Int()
				}
			}
		}
	}
	return info.ModTime().UnixNano()
}
