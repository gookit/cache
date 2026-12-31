package cache

import (
	"crypto/md5"
	"encoding/hex"
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// FileCache definition.
type FileCache struct {
	BaseDriver
	// caches in memory
	MemoryCache
	// cache directory path
	cacheDir string
	// DisableMemCache disable cache in memory
	DisableMemCache bool
	// FilePrefix cache file prefix
	// FilePrefix string
	// security key for generate cache file name.
	securityKey string
}

// NewFileCache create a FileCache instance
func NewFileCache(dir string, pfxAndKey ...string) *FileCache {
	if dir == "" { // empty, use system tmp dir
		dir = os.TempDir()
	}

	c := &FileCache{
		cacheDir: dir,
		// init a memory cache.
		MemoryCache: MemoryCache{caches: make(map[string]*Item)},
	}

	if ln := len(pfxAndKey); ln > 0 {
		// c.prefix = pfxAndKey[0]
		c.opt.Prefix = pfxAndKey[0]

		if ln > 1 {
			c.securityKey = pfxAndKey[1]
		}
	}

	return c
}

// Has cache key. will check expire time
func (c *FileCache) Has(key string) bool {
	return c.get(key) != nil
}

// Get value by key
func (c *FileCache) Get(key string) any {
	return c.get(key)
}

func (c *FileCache) get(key string) any {
	// read cache from memory
	c.lock.RLock()
	val := c.MemoryCache.get(key)
	c.lock.RUnlock()
	if val != nil {
		return val
	}

	// read cache from file
	bs, err := ioutil.ReadFile(c.GetFilename(key))
	if err != nil {
		c.SetLastErr(err)
		return nil
	}

	item := &Item{}
	if err = c.UnmarshalTo(bs, item); err != nil {
		c.SetLastErr(err)
		return nil
	}

	// check expired
	if item.Expired() {
		c.SetLastErr(c.del(key))
		return nil
	}

	c.lock.Lock()
	c.caches[key] = item // save to memory.
	c.lock.Unlock()
	return item.Val
}

// Set value by key
func (c *FileCache) Set(key string, val any, ttl time.Duration) (err error) {
	c.lock.Lock()
	defer c.lock.Unlock()

	return c.set(key, val, ttl)
}

func (c *FileCache) set(key string, val any, ttl time.Duration) (err error) {
	err = c.MemoryCache.set(key, val, ttl)
	if err != nil {
		return
	}

	// cache item data to file
	bs, err := c.MustMarshal(c.caches[key])
	if err != nil {
		c.SetLastErr(err)
		return
	}

	file := c.GetFilename(key)
	dir := filepath.Dir(file)
	if err = os.MkdirAll(dir, 0755); err != nil {
		c.SetLastErr(err)
		return
	}

	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.Write(bs)
	return
}

// Del value by key
func (c *FileCache) Del(key string) error {
	c.lock.Lock()
	defer c.lock.Unlock()

	return c.del(key)
}

func (c *FileCache) del(key string) error {
	if err := c.MemoryCache.del(key); err != nil {
		return err
	}

	file := c.GetFilename(key)
	if fileExists(file) {
		return os.Remove(file)
	}

	return nil
}

// GetMulti values by multi key
func (c *FileCache) GetMulti(keys []string) map[string]any {
	c.lock.RLock()
	defer c.lock.RUnlock()

	data := make(map[string]any, len(keys))
	for _, key := range keys {
		data[key] = c.get(key)
	}

	return data
}

// SetMulti values by multi key
func (c *FileCache) SetMulti(values map[string]any, ttl time.Duration) (err error) {
	c.lock.Lock()
	defer c.lock.Unlock()

	for key, val := range values {
		if err = c.set(key, val, ttl); err != nil {
			return
		}
	}
	return
}

// DelMulti values by multi key
func (c *FileCache) DelMulti(keys []string) error {
	c.lock.Lock()
	defer c.lock.Unlock()

	for _, key := range keys {
		_ = c.del(key)
	}
	return nil
}

// Close cache
func (c *FileCache) Close() error {
	return nil
}

// Clear caches and files.
//
// Only the files written by a cache with the same directory and prefix are removed.
// The directory can hold other files, eg: it is the system temp dir by default.
func (c *FileCache) Clear() error {
	c.lock.Lock()
	defer c.lock.Unlock()

	c.caches = nil

	dirs, err := os.ReadDir(c.cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for _, dir := range dirs {
		if dir.IsDir() && isHex(dir.Name(), 6) {
			if err := c.clearSubDir(dir.Name()); err != nil {
				return err
			}
		}
	}
	return nil
}

// clearSubDir remove the cache files in a sub dir, see GetFilename for the file path.
func (c *FileCache) clearSubDir(name string) error {
	subDir := filepath.Join(c.cacheDir, name)
	// the prefix can contain a path, eg: "app/"
	pfxDir, pfxName := path.Split(c.opt.Prefix)
	fileDir := filepath.Join(subDir, pfxDir)

	files, err := os.ReadDir(fileDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	removed := false
	for _, file := range files {
		hash, ok := strings.CutPrefix(file.Name(), pfxName)
		if !ok || file.IsDir() {
			continue
		}

		hash, ok = strings.CutSuffix(hash, ".data")
		if !ok || !isHex(hash, 32) || !strings.HasPrefix(hash, name) {
			continue
		}

		if err := os.Remove(filepath.Join(fileDir, file.Name())); err != nil && !os.IsNotExist(err) {
			return err
		}
		removed = true
	}

	if removed {
		// fails if there are other files in the dir, then it must be kept.
		_ = os.Remove(fileDir)
		_ = os.Remove(subDir)
	}
	return nil
}

// isHex reports whether s is a lower case hex string of the given length.
func isHex(s string, length int) bool {
	return len(s) == length && strings.Trim(s, "0123456789abcdef") == ""
}

// GetFilename cache file name build
func (c *FileCache) GetFilename(key string) string {
	h := md5.New()
	if c.securityKey != "" {
		h.Write([]byte(c.securityKey + key))
	} else {
		h.Write([]byte(key))
	}

	str := hex.EncodeToString(h.Sum(nil))

	// return fmt.Sprintf("%s/%s/%s.data", c.cacheDir, str[0:6], c.prefix+str)
	return strings.Join([]string{c.cacheDir, str[0:6], c.opt.Prefix + str + ".data"}, "/")
}

// fileExists reports whether the named file or directory exists.
func fileExists(name string) bool {
	if _, err := os.Stat(name); err != nil {
		if os.IsNotExist(err) {
			return false
		}
	}
	return true
}
