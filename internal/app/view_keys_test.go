package app

import (
	"slices"
	"testing"

	"github.com/llehouerou/waves/internal/app/navctl"
)

// ctrl+right and ctrl+left go through the views the header shows, wrapping at
// the ends, and give the navigator the focus as the F keys do.
func TestViewKeys_StepThroughTheViews(t *testing.T) {
	withSlskd, _ := newDownloadsTestModel(t)
	withoutSlskd := newLibraryTestModel(t, nil)

	const library, files, playlists, downloads = navctl.ViewLibrary, navctl.ViewFileBrowser, navctl.ViewPlaylists, navctl.ViewDownloads
	tests := map[string]struct {
		m    Model
		from string
		key  string
		want []navctl.ViewMode
	}{
		"right":                           {withSlskd, "f1", "ctrl+right", []navctl.ViewMode{files, playlists, downloads, library}},
		"left":                            {withSlskd, "f1", "ctrl+left", []navctl.ViewMode{downloads, playlists, files, library}},
		"right without slskd":             {withoutSlskd, "f1", "ctrl+right", []navctl.ViewMode{files, playlists, library}},
		"left without slskd":              {withoutSlskd, "f1", "ctrl+left", []navctl.ViewMode{playlists, files, library}},
		"right from the hidden downloads": {withoutSlskd, "f4", "ctrl+right", []navctl.ViewMode{library}},
		"left from the hidden downloads":  {withoutSlskd, "f4", "ctrl+left", []navctl.ViewMode{playlists}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			m, _ := updateModel(t, tt.m, keyMsg(tt.from))
			var got []navctl.ViewMode
			for range tt.want {
				m.SetFocus(navctl.FocusQueue)
				m, _ = updateModel(t, m, keyMsg(tt.key))
				got = append(got, m.Navigation.ViewMode())
				if !m.Navigation.IsNavigatorFocused() {
					t.Errorf("in %s, the queue kept the focus", m.Navigation.ViewMode())
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("views = %v, want %v", got, tt.want)
			}
		})
	}
}
