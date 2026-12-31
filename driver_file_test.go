package cache_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/cache"
	"github.com/gookit/goutil/testutil/assert"
)

func TestFileCache_Clear_keepOtherFiles(t *testing.T) {
	// use a fake system temp dir, it is the default cache dir
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir) // unix
	t.Setenv("TMP", dir)    // windows
	assert.Eq(t, filepath.Clean(dir), filepath.Clean(os.TempDir()))

	c := cache.NewFileCache("")
	assert.NoErr(t, c.Set("key", "value", cache.OneMinutes))
	// a file from an earlier run, the new instance has not read it
	assert.NoErr(t, cache.NewFileCache("").Set("key2", "value2", cache.OneMinutes))

	others := []string{
		filepath.Join(dir, "other.txt"),
		filepath.Join(dir, "other-app", "data.db"),
		filepath.Join(dir, "abcdef", "notes.data"),
		filepath.Join(filepath.Dir(c.GetFilename("key")), "other.txt"),
	}
	for _, file := range others {
		assert.NoErr(t, os.MkdirAll(filepath.Dir(file), 0755))
		assert.NoErr(t, os.WriteFile(file, []byte("data"), 0644))
	}

	assert.NoErr(t, c.Clear())

	for _, file := range others {
		_, err := os.Stat(file)
		assert.NoErr(t, err)
	}
	for _, key := range []string{"key", "key2"} {
		_, err := os.Stat(c.GetFilename(key))
		assert.True(t, os.IsNotExist(err))
	}
	// the sub dir is removed when it is empty
	_, err := os.Stat(filepath.Dir(c.GetFilename("key2")))
	assert.True(t, os.IsNotExist(err))

	// clear again
	assert.NoErr(t, c.Clear())
}

func TestFileCache_Clear_withPrefix(t *testing.T) {
	for _, prefix := range []string{"app_", "app/", "app/v1_"} {
		dir := t.TempDir()
		c := cache.NewFileCache(dir, prefix)
		other := cache.NewFileCache(dir, "other_")
		assert.NoErr(t, c.Set("key", "value", cache.OneMinutes))
		assert.NoErr(t, other.Set("key", "value", cache.OneMinutes))

		assert.NoErr(t, c.Clear())

		assert.False(t, c.Has("key"))
		_, err := os.Stat(other.GetFilename("key"))
		assert.NoErr(t, err)
	}
}

func TestFileCache_Clear_dirNotExist(t *testing.T) {
	assert.NoErr(t, cache.NewFileCache(filepath.Join(t.TempDir(), "not-exist")).Clear())
}
