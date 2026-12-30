package navigator

// IconType represents the type of icon to display for a node.
type IconType int

const (
	IconFolder IconType = iota
	IconAudio
	IconArtist
	IconAlbum
	IconPlaylist
)

// Node represents an item that can be displayed and potentially navigated into.
type Node interface {
	ID() string
	DisplayName() string
	IsContainer() bool
	IconType() IconType
}

// PreviewProvider is an optional interface that nodes can implement
// to provide custom preview content for the right column.
type PreviewProvider interface {
	// PreviewLines returns lines to display in the preview column.
	// Returns nil to use default behavior (show children).
	PreviewLines() []string
}

// PreviewProviderWithWidth is an optional interface for nodes that need
// the column width to render their preview (e.g., for wrapping long text).
type PreviewProviderWithWidth interface {
	// PreviewLinesWithWidth returns lines to display, given the column width.
	// Returns nil to use default behavior (show children).
	PreviewLinesWithWidth(width int) []string
}

// SlowSource is an optional interface of a Source whose reads (Children and
// NodeFromID) may take long, a folder of a network share say. The navigator
// waits listGrace for one, then goes on and shows its answer when it comes:
// these reads run off the event loop, several at once. The reads of any other
// source are waited for.
type SlowSource[T Node] interface {
	// NameOf returns the name of the node id from the ID alone: what the
	// header shows as being opened while the node is looked up.
	NameOf(id string) string

	// ForgetListing makes the next Children of node a new read: one still
	// running may predate a change of its contents.
	ForgetListing(node T)
}

// TrackIDProvider is an optional interface for nodes that represent library tracks.
// Nodes implementing this can have their track ID extracted for favorites display.
type TrackIDProvider interface {
	// TrackID returns the library track ID, or 0 if not a library track.
	TrackID() int64
}

// Source provides data and navigation logic for the navigator.
type Source[T Node] interface {
	// Root returns the root container node.
	Root() T

	// Children returns the children of a container node.
	// Returns empty slice if node has no children.
	Children(parent T) ([]T, error)

	// Parent returns the parent of a node, or nil if at root.
	Parent(node T) *T

	// DisplayPath returns a human-readable path for display in the header.
	DisplayPath(node T) string

	// NodeFromID creates a node from its ID. found is false, with no error,
	// for an ID that names no node; err is a read that failed, which is
	// never taken for "no such node".
	NodeFromID(id string) (node T, found bool, err error)
}
