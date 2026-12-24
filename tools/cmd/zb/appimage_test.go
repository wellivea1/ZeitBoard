package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// What dpkg-query says on a computer with a browser, which has a libvulkan.so.1 of its own.
const withABrowser = `diversion by glx-diversions from: /usr/lib/x86_64-linux-gnu/libGLESv2.so.2
microsoft-edge-stable: /opt/microsoft/msedge/libvulkan.so.1
libvulkan1:amd64: /usr/lib/x86_64-linux-gnu/libvulkan.so.1
libgles2:amd64, mesa-other:amd64: /usr/lib/x86_64-linux-gnu/libGLESv2.so.2
dpkg-query: no path found matching pattern */libghost.so.1`

func TestALibraryIsCreditedToThePackageItIsFrom(t *testing.T) {
	mark := func(path string) (string, error) {
		switch {
		case strings.HasPrefix(path, "/opt/"):
			return "the browser's", nil
		case strings.HasSuffix(path, "/libplain.so"):
			return "", errors.New("no build ID")
		}
		return "the system's", nil
	}
	got, err := ownersOf([]string{"/work/usr/lib/libvulkan.so.1", "/work/usr/lib/libGLESv2.so.2", "/work/usr/lib/more/libvulkan.so.1"}, withABrowser, mark)
	if want := []string{"libgles2:amd64", "libvulkan1:amd64", "mesa-other:amd64"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("it named %q, %v", got, err)
	}
	for file, why := range map[string]string{
		"/work/usr/lib/libghost.so.1": "no package of the system has this libghost.so.1",
		"/work/usr/lib/libplain.so":   "no build ID",
	} {
		if got, err := ownersOf([]string{file}, withABrowser, mark); err == nil || err.Error() != why {
			t.Errorf("%s: %q, %v", file, got, err)
		}
	}
	// Where only the browser has a library of that name, it is not the browser's either.
	if got, err := ownersOf([]string{"/work/usr/lib/libvulkan.so.1"}, "microsoft-edge-stable: /opt/microsoft/msedge/libvulkan.so.1", mark); err == nil {
		t.Errorf("the browser was credited: %q", got)
	}
}
