package infrastructure

import (
	"ci-simple/internal/domain"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var idPattern = regexp.MustCompile("^[a-f0-9]{32}$")

type Disk struct{ Root string }

func (d Disk) path(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", fmt.Errorf("неверный ID")
	}
	return filepath.Join(d.Root, id), nil
}
func (d Disk) Put(id string, b []byte) error {
	path, err := d.path(id)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(d.Root, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(d.Root, "tmp-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func (d Disk) Get(id string) ([]byte, error) {
	p, e := d.path(id)
	if e != nil {
		return nil, e
	}
	return os.ReadFile(p)
}
func (d Disk) Save(id string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return d.Put(id, b)
}
func (d Disk) Load(id string, v any) error {
	b, e := d.Get(id)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func (d Disk) Reports(assignment string) ([]domain.Report, error) {
	result := []domain.Report{}
	entries, err := os.ReadDir(d.Root)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !idPattern.MatchString(entry.Name()) {
			continue
		}
		var r domain.Report
		if err := d.Load(entry.Name(), &r); err != nil {
			return nil, err
		}
		if r.Assignment == assignment {
			result = append(result, r)
		}
	}
	return result, nil
}
