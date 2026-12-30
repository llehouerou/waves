package navigator

import (
	"os"
	"path/filepath"
	"slices"
	"sort"

	"golang.org/x/sync/singleflight"

	"github.com/llehouerou/waves/internal/linkfs"
	"github.com/llehouerou/waves/internal/tags"
)

// FileNode represents a file or directory.
type FileNode struct {
	path  string
	name  string
	isDir bool
}

func (n FileNode) ID() string { return n.path }

func (n FileNode) DisplayName() string { return n.name }

func (n FileNode) IsContainer() bool { return n.isDir }

func (n FileNode) IconType() IconType {
	if n.isDir {
		return IconFolder
	}
	return IconAudio
}

// FileSource provides filesystem navigation. It is a SlowSource: its folders
// may be on a share.
type FileSource struct {
	root string
	// readDir reads the entries of a folder: os.ReadDir. Tests replace it to
	// hold a folder.
	readDir func(string) ([]os.DirEntry, error)
	// listings holds one read per folder at a time: a stuck one holds a system
	// thread.
	listings singleflight.Group
}

// NewFileSource creates a new filesystem source starting at the given path.
func NewFileSource(startPath string) (*FileSource, error) {
	absPath, err := filepath.Abs(startPath)
	if err != nil {
		return nil, err
	}
	return &FileSource{root: absPath, readDir: os.ReadDir}, nil
}

func (s *FileSource) Root() FileNode {
	info, err := os.Stat(s.root)
	if err != nil {
		return FileNode{path: s.root, name: filepath.Base(s.root), isDir: true}
	}
	return FileNode{path: s.root, name: info.Name(), isDir: info.IsDir()}
}

// Children lists the folders and music files of parent, folders first. An
// entry that is a symbolic link is what it points to: a folder, a music file,
// or nothing when its target is missing; it keeps its own path.
func (s *FileSource) Children(parent FileNode) ([]FileNode, error) {
	if !parent.isDir {
		return nil, nil
	}

	v, err, _ := s.listings.Do(parent.path, func() (any, error) { return s.list(parent.path) })
	nodes, _ := v.([]FileNode)
	// The read is shared: each caller gets a slice of its own.
	return slices.Clone(nodes), err
}

// NameOf implements SlowSource.
func (s *FileSource) NameOf(id string) string { return filepath.Base(id) }

// ForgetListing implements SlowSource.
func (s *FileSource) ForgetListing(node FileNode) { s.listings.Forget(node.path) }

// list reads folder for Children.
func (s *FileSource) list(folder string) ([]FileNode, error) {
	entries, err := s.readDir(folder)
	if err != nil {
		return nil, err
	}

	nodes := make([]FileNode, 0, len(entries))
	for _, e := range entries {
		name := e.Name()

		// Skip hidden files and directories
		if linkfs.Hidden(name) {
			continue
		}

		// Only include directories and music files, a symbolic link
		// taken for what it points to
		path := filepath.Join(folder, name)
		kind := linkfs.KindOf(path, e)
		if kind == linkfs.None || kind == linkfs.File && !tags.IsMusicFile(path) {
			continue
		}

		nodes = append(nodes, FileNode{
			path:  path,
			name:  name,
			isDir: kind == linkfs.Dir,
		})
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].isDir != nodes[j].isDir {
			return nodes[i].isDir
		}
		return nodes[i].name < nodes[j].name
	})

	return nodes, nil
}

func (s *FileSource) Parent(node FileNode) *FileNode {
	parentPath := filepath.Dir(node.path)
	if parentPath == node.path {
		return nil // at root
	}

	return &FileNode{
		path:  parentPath,
		name:  filepath.Base(parentPath),
		isDir: true,
	}
}

func (s *FileSource) DisplayPath(node FileNode) string {
	return node.path
}

// NodeFromID is the file or folder at the path id. A path it cannot stat is
// no node.
func (s *FileSource) NodeFromID(id string) (FileNode, bool, error) {
	info, err := os.Stat(id)
	if err != nil {
		return FileNode{}, false, nil //nolint:nilerr // a path that cannot be stat'ed is no node
	}
	return FileNode{
		path:  id,
		name:  filepath.Base(id),
		isDir: info.IsDir(),
	}, true, nil
}
