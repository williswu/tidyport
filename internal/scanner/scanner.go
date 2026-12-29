package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/williswu/tidyport/internal/model"
)

var VideoExts = map[string]bool{
	".mkv": true, ".mp4": true, ".avi": true, ".rmvb": true,
	".ts": true, ".m2ts": true, ".mov": true, ".wmv": true,
	".flv": true, ".iso": true, ".webm": true,
}

var SubtitleExts = map[string]bool{
	".srt": true, ".ass": true, ".ssa": true, ".sub": true,
	".idx": true, ".vtt": true, ".sup": true,
}

var IgnoredDirs = map[string]bool{
	"@eaDir": true, "#recycle": true, ".git": true, ".workbuddy": true,
	"Extras": true, "Specials": true,
}

func IsIgnoredFile(name string) bool {
	lower := strings.ToLower(name)
	if name == ".DS_Store" || lower == "thumbs.db" || strings.HasPrefix(name, "._") || strings.HasPrefix(name, "~$") {
		return true
	}
	for _, suf := range []string{".downloading", ".!qb", ".part", ".tmp", ".crdownload"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}

type ScanResult struct {
	Videos        []model.MediaSignal
	OrphanSubDirs []model.OrphanSubDir
	EmptyDirs     []string
}

func Scan(root, quarantineSubdir string) (*ScanResult, error) {
	res := &ScanResult{}
	if quarantineSubdir == "" {
		quarantineSubdir = "_待清理_隔离区"
	}

	type dirInfo struct {
		absDir string
		relDir string
		vids   []string
		subs   []string
	}
	dirMap := map[string]*dirInfo{}

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (IgnoredDirs[name] || name == quarantineSubdir || strings.HasPrefix(name, "_待清理")) {
				return filepath.SkipDir
			}
			rel, _ := filepath.Rel(root, p)
			dirMap[p] = &dirInfo{absDir: p, relDir: rel}
			return nil
		}
		if IsIgnoredFile(name) {
			return nil
		}
		parent := filepath.Dir(p)
		di := dirMap[parent]
		if di == nil {
			rel, _ := filepath.Rel(root, parent)
			di = &dirInfo{absDir: parent, relDir: rel}
			dirMap[parent] = di
		}
		ext := strings.ToLower(filepath.Ext(name))
		if VideoExts[ext] {
			di.vids = append(di.vids, p)
		} else if SubtitleExts[ext] {
			di.subs = append(di.subs, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for _, di := range dirMap {
		if len(di.vids) == 0 {
			if di.absDir != root && len(di.subs) > 0 {
				res.OrphanSubDirs = append(res.OrphanSubDirs, model.OrphanSubDir{
					AbsDir:    di.absDir,
					RelDir:    di.relDir,
					DirName:   filepath.Base(di.absDir),
					Subtitles: di.subs,
				})
			}
			continue
		}

		subNames := make([]string, 0, len(di.subs))
		for _, sp := range di.subs {
			subNames = append(subNames, filepath.Base(sp))
		}

		// Determine media type hint from relative path
		typeHint := ""
		normRel := filepath.ToSlash(di.relDir)
		switch {
		case strings.HasPrefix(normRel, "电视剧") || strings.Contains(strings.ToLower(normRel), "season "):
			typeHint = "tv"
		case strings.HasPrefix(normRel, "Movie") || strings.HasPrefix(normRel, "电影"):
			typeHint = "movie"
		}

		parentName := ""
		if di.absDir != root {
			parentName = filepath.Base(di.absDir)
		}

		for _, vp := range di.vids {
			info, err := os.Stat(vp)
			if err != nil {
				continue
			}
			var nlink, ino uint64 = 1, 0
			if st, ok := info.Sys().(*syscall.Stat_t); ok {
				nlink = uint64(st.Nlink)
				ino = st.Ino
			}
			rel, _ := filepath.Rel(root, vp)
			fname := filepath.Base(vp)
			ext := filepath.Ext(fname)
			sig := model.MediaSignal{
				AbsPath:           vp,
				RelPath:           rel,
				Filename:          fname,
				ParentDir:         parentName,
				Ext:               ext,
				FileSizeBytes:     info.Size(),
				FileSizeMB:        float64(info.Size()) / (1024 * 1024),
				Nlink:             nlink,
				Inode:             ino,
				SiblingSubtitles:  subNames,
				EpisodeCountInDir: len(di.vids),
				MediaTypeHint:     typeHint,
			}
			res.Videos = append(res.Videos, sig)
		}
	}

	return res, nil
}
