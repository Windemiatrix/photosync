package config

import "github.com/Windemiatrix/photosync/internal/domain"

// Policies returns the policies of the section sync. When the file leaves
// remote_priority out, RemotePriority is the names of the remotes in the
// order of the file; an empty list stays empty. The slices are those of c.
func (c Config) Policies() domain.Policies {
	s, p := c.Sync, c.Sync.Policies
	priority := s.RemotePriority
	if priority == nil {
		for _, r := range c.Remotes {
			priority = append(priority, r.Name)
		}
	}
	return domain.Policies{
		Conflict:           p.Conflict,
		Deletes:            p.Deletes,
		DerivedCopy:        p.DerivedCopy,
		MultiAlbum:         p.MultiAlbum,
		UnsupportedFormats: p.UnsupportedFormats,
		EditedFiles:        p.EditedFiles,
		Hidden:             p.Hidden,
		Burst:              p.Burst,
		DeleteEmptyAlbums:  p.DeleteEmptyAlbums,
		AlbumsForPersonal:  p.AlbumsForPersonal,
		RemotePriority:     priority,
		EditedDirs:         s.EditedDirs,
		SettleMinutes:      s.SettleMinutes,
		QuarantineKeepDays: s.QuarantineKeepDays,
		Templates:          domain.Templates(s.Templates),
	}
}
