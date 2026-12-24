package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// fetched is a file from elsewhere that a build needs, by what is in it: a file
// that changed there is not the one that was looked at.
type fetched struct {
	name, address, sha256 string
}

var innoSetup = fetched{
	name:    "innosetup-6.7.4.exe",
	address: "https://github.com/jrsoftware/issrc/releases/download/is-6_7_4/innosetup-6.7.4.exe",
	sha256:  "a549929319f9120716677c685535ca4671e4b937b5fdc87e2585f32d8eb30e8c",
}

// fetch gives a file's place under .tools, downloading it the first time.
func (t *tool) fetch(file fetched) (string, error) {
	path := filepath.Join(t.root, ".tools", file.name)
	if sum, err := sumOf(path); err == nil && sum == file.sha256 {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	fmt.Println("· fetch", file.address)
	client := http.Client{Timeout: 10 * time.Minute}
	response, err := client.Get(file.address)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s answered %s", file.address, response.Status)
	}
	temporary := path + ".part"
	out, err := os.Create(temporary)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, response.Body)
	if err := errors.Join(err, out.Close()); err != nil {
		return "", err
	}
	sum, err := sumOf(temporary)
	if err != nil {
		return "", err
	}
	if sum != file.sha256 {
		_ = os.Remove(temporary)
		return "", fmt.Errorf("%s is not the file this was written for: its SHA-256 is %s", file.address, sum)
	}
	if err := os.Chmod(temporary, 0o755); err != nil { // Some are programs.
		return "", err
	}
	return path, os.Rename(temporary, path)
}

func sumOf(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
