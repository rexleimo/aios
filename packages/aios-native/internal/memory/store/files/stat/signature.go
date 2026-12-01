package stat

import "os"

type Signature struct {
	Exists                  bool
	Size, Modified, Changed int64
}

func Read(file string) (Signature, error) {
	info, err := os.Stat(file)
	if os.IsNotExist(err) {
		return Signature{}, nil
	}
	if err != nil {
		return Signature{}, err
	}
	if !info.Mode().IsRegular() {
		return Signature{}, nil
	}
	changed, err := changeTime(file, info)
	if err != nil {
		return Signature{}, err
	}
	return Signature{true, info.Size(), info.ModTime().UnixNano(), changed}, nil
}
