// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
)

type idbComparer struct{}

func (idbComparer) Compare(a, b []byte) int           { return bytes.Compare(a, b) }
func (idbComparer) Name() string                      { return "idb_cmp1" }
func (idbComparer) Successor(dst, a []byte) []byte    { return nil }
func (idbComparer) Separator(dst, a, b []byte) []byte { return nil }

func GetDefaultPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config/Lunatask/Partitions/%20app/IndexedDB/file__0.indexeddb.leveldb")
}

func GetMasterPassword() (string, error) {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".config", "lune", "secrets.json")
	f, err := os.ReadFile(path)
	if err != nil {
		return "", nil
	}
	data := make(map[string]string)
	json.Unmarshal(f, &data)
	return data["master-password"], nil
}

func SetMasterPassword(password string) error {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".config", "lune", "secrets.json")
	data := make(map[string]string)
	if f, err := os.ReadFile(path); err == nil {
		json.Unmarshal(f, &data)
	}
	data["master-password"] = password
	f, _ := json.Marshal(data)
	os.MkdirAll(filepath.Dir(path), 0700)
	return os.WriteFile(path, f, 0600)
}

var (
	nameCache   = make(map[string]string)
	cacheWarmed = false
)

// WarmCache loads all names (tasks, notes, areas, notebooks) into memory.
func WarmCache() error {
	if cacheWarmed {
		return nil
	}

	dbPath := GetDefaultPath()
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil
	}

	o := &opt.Options{
		Comparer: idbComparer{},
		ReadOnly: true,
	}

	db, err := leveldb.OpenFile(dbPath, o)
	if err != nil {
		return err
	}
	defer db.Close()

	iter := db.NewIterator(nil, nil)
	defer iter.Release()

	idUtf8 := []byte("\"id\"")
	nameUtf8 := []byte("\"name\"")
	titleUtf8 := []byte("\"title\"")

	idUtf16 := toUtf16("\"id\"")
	nameUtf16 := toUtf16("\"name\"")
	titleUtf16 := toUtf16("\"title\"")

	for iter.Next() {
		val := iter.Value()

		hasId := bytes.Contains(val, idUtf8) || bytes.Contains(val, idUtf16)
		hasName := bytes.Contains(val, nameUtf8) || bytes.Contains(val, nameUtf16)
		hasTitle := bytes.Contains(val, titleUtf8) || bytes.Contains(val, titleUtf16)

		if hasId && (hasName || hasTitle) {
			id := extractField(val, "id")
			name := extractField(val, "name")
			if name == "" {
				name = extractField(val, "title")
			}
			if id != "" && name != "" {
				nameCache[id] = cleanName(name)
			}
		}
	}
	cacheWarmed = true
	return nil
}

// FindAreaIDByName searches for an area ID by its name in the cache.
func FindAreaIDByName(name string) string {
	if !cacheWarmed {
		_ = WarmCache()
	}

	nameLower := strings.ToLower(name)
	for id, n := range nameCache {
		if strings.ToLower(n) == nameLower {
			return id
		}
	}
	// Try partial match if no exact match
	for id, n := range nameCache {
		if strings.Contains(strings.ToLower(n), nameLower) {
			return id
		}
	}
	return ""
}

// EnrichTask attempts to find the task or note name in the cache.
func EnrichTask(taskID string) (string, error) {
	if !cacheWarmed {
		_ = WarmCache()
	}
	return nameCache[taskID], nil
}

// GetNoteContent retrieves the content of a note from the local database.
func GetNoteContent(noteID string) (string, error) {
	dbPath := GetDefaultPath()
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return "", fmt.Errorf("local database not found")
	}

	o := &opt.Options{Comparer: idbComparer{}, ReadOnly: true}

	db, err := leveldb.OpenFile(dbPath, o)
	if err != nil {
		return "", err
	}
	defer db.Close()

	iter := db.NewIterator(nil, nil)
	defer iter.Release()

	noteID16 := toUtf16(noteID)

	for iter.Next() {
		val := iter.Value()
		if bytes.Contains(val, []byte(noteID)) || bytes.Contains(val, noteID16) {
			content := extractField(val, "content")
			if content != "" {
				return content, nil
			}
		}
	}
	return "", fmt.Errorf("nota não encontrada")
}

// CompleteID searches for the full UUID by an 8-character prefix.
func CompleteID(prefix string) string {
	if len(prefix) != 8 {
		return prefix
	}

	if !cacheWarmed {
		_ = WarmCache()
	}

	for id := range nameCache {
		if strings.HasPrefix(id, prefix) {
			return id
		}
	}
	return prefix
}

// Area represents a Lunatask area found in the local database.
type Area struct {
	ID   string
	Name string
}

// ListLocalAreas scans the database for all areas using V8-serialized property matching.
func ListLocalAreas() ([]Area, error) {
	dbPath := GetDefaultPath()
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		return nil, nil
	}

	o := &opt.Options{
		Comparer: idbComparer{},
		ReadOnly: true,
	}

	db, err := leveldb.OpenFile(dbPath, o)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	iter := db.NewIterator(nil, nil)
	defer iter.Release()

	areas := make([]Area, 0)
	for iter.Next() {
		val := iter.Value()

		// In V8 serialization, "modelType" is 22 09 6d 6f 64 65 6c 54 79 70 65
		// and "area" is 22 04 61 72 65 61
		if bytes.Contains(val, []byte("\x22\x09modelType")) && bytes.Contains(val, []byte("\x22\x04area")) {
			// Find the JSON blob in the "data" property
			dataIdx := bytes.Index(val, []byte("\x22\x04data"))
			if dataIdx != -1 {
				start := bytes.IndexByte(val[dataIdx:], '{')
				if start != -1 {
					start += dataIdx
					end := bytes.LastIndexByte(val, '}')
					if end > start {
						jsonBytes := val[start : end+1]
						id := extractField(jsonBytes, "id")
						name := extractField(jsonBytes, "name")
						if id != "" && name != "" {
							areas = append(areas, Area{
								ID:   id,
								Name: cleanName(name),
							})
						}
					}
				}
			}
		}
	}
	return areas, nil
}

func truncateString(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

func extractFieldFromString(data, field string) string {
	re := regexp.MustCompile(`"` + field + `"\s*:\s*"([^"]+)"`)
	matches := re.FindSubmatch([]byte(data))
	if len(matches) > 1 {
		return string(matches[1])
	}
	return ""
}

func toUtf16(s string) []byte {
	res := make([]byte, 0, len(s)*2)
	for _, r := range s {
		res = append(res, byte(r), 0)
	}
	return res
}

func extractField(data []byte, field string) string {
	fieldUtf8 := []byte("\"" + field + "\"")
	fieldUtf16 := toUtf16("\"" + field + "\"")

	var startIdx int
	var isUtf16 bool

	if idx := bytes.Index(data, fieldUtf8); idx != -1 {
		startIdx = idx + len(fieldUtf8)
		isUtf16 = false
	} else if idx := bytes.Index(data, fieldUtf16); idx != -1 {
		startIdx = idx + len(fieldUtf16)
		isUtf16 = true
	} else {
		return ""
	}

	// Skip colon and spaces
	if isUtf16 {
		colon16 := toUtf16(":")
		if idx := bytes.Index(data[startIdx:], colon16); idx != -1 {
			startIdx += idx + len(colon16)
		}
		quote16 := toUtf16("\"")
		idx := bytes.Index(data[startIdx:], quote16)
		if idx == -1 {
			return ""
		}
		startIdx += idx + len(quote16)

		// Find closing quote (interleaved with nulls)
		endIdx := -1
		for i := startIdx; i < len(data)-1; i += 2 {
			if data[i] == '"' && data[i+1] == 0 {
				// Check if escaped
				if i >= 2 && data[i-2] == '\\' && data[i-1] == 0 {
					continue
				}
				endIdx = i
				break
			}
		}
		if endIdx == -1 {
			return ""
		}
		return cleanName(string(data[startIdx:endIdx]))
	} else {
		if idx := bytes.IndexByte(data[startIdx:], ':'); idx != -1 {
			startIdx += idx + 1
		}
		idx := bytes.IndexByte(data[startIdx:], '"')
		if idx == -1 {
			return ""
		}
		startIdx += idx + 1

		endIdx := -1
		for i := startIdx; i < len(data); i++ {
			if data[i] == '"' {
				// Check if escaped
				if i > 0 && data[i-1] == '\\' {
					continue
				}
				endIdx = i
				break
			}
		}
		if endIdx == -1 {
			return ""
		}
		return cleanName(string(data[startIdx:endIdx]))
	}
}

func cleanName(s string) string {
	if s == "" {
		return ""
	}

	b := []byte(s)

	// Check for UTF-16LE pattern (interleaved nulls)
	isUtf16 := false
	if len(b) >= 2 {
		nullCount := 0
		for i := 1; i < len(b); i += 2 {
			if b[i] == 0 {
				nullCount++
			}
		}
		if nullCount > len(b)/4 {
			isUtf16 = true
		}
	}

	if isUtf16 && len(b)%2 == 0 {
		utf16s := make([]uint16, len(b)/2)
		for i := 0; i < len(utf16s); i++ {
			utf16s[i] = binary.LittleEndian.Uint16(b[i*2:])
		}
		s = string(utf16.Decode(utf16s))
		b = []byte(s)
	}

	// Now check if it's valid UTF-8. If not, it's likely Latin-1 (ISO-8859-1)
	if !utf8.Valid(b) {
		runes := make([]rune, len(b))
		for i, v := range b {
			runes[i] = rune(v)
		}
		return string(runes)
	}

	// Even if it is valid UTF-8, it might contain null bytes from a messy extraction
	return strings.ReplaceAll(s, "\x00", "")
}

func isEncrypted(s string) bool {
	return len(s) > 40 && !strings.Contains(s, " ")
}

func truncate(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}
