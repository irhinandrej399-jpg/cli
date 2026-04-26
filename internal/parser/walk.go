package parser

import (
	"fmt"
	"os"
	"path/filepath"
)

// FileEntry представляет один файл конфигурации
type FileEntry struct {
	Path string
	Data map[string]interface{}
	Warn string // предупреждение о правах доступа
}

// WalkDir рекурсивно обходит директорию и парсит все конфигурационные файлы
func WalkDir(root string) ([]FileEntry, error) {
	var entries []FileEntry

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		ext := filepath.Ext(path)
		format := formatFromExt(ext)
		if format == FormatUnknown {
			return nil
		}

		warn := CheckFilePermissions(path)

		data, err := ParseFile(path)
		if err != nil {
			// Не прерываем обход из-за одного битого файла
			fmt.Fprintf(os.Stderr, "⚠ Пропускаем %s: %v\n", path, err)
			return nil
		}

		entries = append(entries, FileEntry{
			Path: path,
			Data: data,
			Warn: warn,
		})
		return nil
	})

	return entries, err
}

// checkFilePermissions проверяет права доступа к файлу
func CheckFilePermissions(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	mode := info.Mode().Perm()
	if mode&0002 != 0 {
		return fmt.Sprintf("⚠ Файл доступен для записи всем пользователям (%s). Рекомендуется chmod 600 или 640.", mode)
	}
	if mode&0004 != 0 {
		return fmt.Sprintf("⚠ Файл доступен для чтения всем пользователям (%s). Для конфигов с секретами рекомендуется chmod 600.", mode)
	}
	return ""
}
