package internal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Duplicates NODE_MODULES_CACHE from the root package: importing that package
// would link packit and its dependencies into this binary (~70 MB).
const nodeModulesCache = "node_modules_cache"

type lockfile struct {
	Packages map[string]struct {
		Resolved string `json:"resolved"`
		Link     bool   `json:"link"`
	} `json:"packages"`
}

func Run(executablePath, appDir string) error {
	fname := strings.Split(executablePath, "/")
	layerPath := filepath.Join(fname[:len(fname)-2]...)
	if filepath.IsAbs(executablePath) {
		layerPath = fmt.Sprintf("/%s", layerPath)
	}

	linkPath, err := os.Readlink(filepath.Join(appDir, "node_modules"))
	if err != nil {
		return err
	}

	linkPath, err = filepath.Abs(linkPath)
	if err != nil {
		return err
	}

	fileInfo, err := os.Stat(linkPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	if fileInfo != nil && fileInfo.IsDir() {
		return nil
	}

	err = resolveWorkspaceModules(appDir, layerPath)
	if err != nil {
		return err
	}

	err = createSymlink(filepath.Join(layerPath, "node_modules"), linkPath)
	if err != nil {
		return err
	}

	cacheFolder := filepath.Join(os.TempDir(), nodeModulesCache)
	return os.Mkdir(cacheFolder, os.ModePerm)
}

func parseLockfile(path string) (lockfile, error) {
	file, err := os.Open(path)
	if err != nil {
		return lockfile{}, fmt.Errorf(`failed to open "package-lock.json": %w`, err)
	}
	defer file.Close()

	var parsed lockfile
	err = json.NewDecoder(file).Decode(&parsed)
	if err != nil {
		return lockfile{}, fmt.Errorf(`failed to parse "package-lock.json": %w`, err)
	}

	return parsed, nil
}

func resolveWorkspaceModules(appDir, layerPath string) error {
	lockFile, err := parseLockfile(filepath.Join(appDir, "package-lock.json"))
	if err != nil {
		return err
	}

	for _, pkg := range lockFile.Packages {
		if pkg.Link {
			linkPath, err := os.Readlink(filepath.Join(appDir, pkg.Resolved))
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				} else {
					return err
				}
			}

			err = createSymlink(filepath.Join(layerPath, pkg.Resolved), linkPath)
			if err != nil {
				return err
			}
		}
	}

	return nil

}

func createSymlink(target, source string) error {
	err := os.RemoveAll(source)
	if err != nil {
		return err
	}

	err = os.MkdirAll(filepath.Dir(source), os.ModePerm)
	if err != nil {
		return err
	}

	return os.Symlink(target, source)
}
