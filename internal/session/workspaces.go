package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gpad/internal/fileio"
)

const DefaultWorkspaceID = "default"

// Workspace identifies a named session and its optional project folder.
type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Root string `json:"root"`
}

// WorkspaceCatalog stores named sessions separately from the legacy Default.
type WorkspaceCatalog struct {
	ActiveID string      `json:"active_id"`
	Named    []Workspace `json:"named"`
}

func (c WorkspaceCatalog) Lookup(id string) (Workspace, bool) {
	if id == DefaultWorkspaceID {
		return Workspace{ID: id, Name: "Default"}, true
	}
	for _, workspace := range c.Named {
		if workspace.ID == id {
			return workspace, true
		}
	}
	return Workspace{}, false
}

func (c WorkspaceCatalog) Current() Workspace {
	if workspace, ok := c.Lookup(c.ActiveID); ok {
		return workspace
	}
	workspace, _ := c.Lookup(DefaultWorkspaceID)
	return workspace
}

func (c WorkspaceCatalog) List() []Workspace {
	workspace, _ := c.Lookup(DefaultWorkspaceID)
	list := make([]Workspace, 1, len(c.Named)+1)
	list[0] = workspace
	return append(list, c.Named...)
}

func LoadWorkspaceCatalog(dir string) (WorkspaceCatalog, error) {
	data, err := os.ReadFile(filepath.Join(dir, "workspaces.json"))
	if errors.Is(err, os.ErrNotExist) {
		return WorkspaceCatalog{ActiveID: DefaultWorkspaceID}, nil
	}
	if err != nil {
		return WorkspaceCatalog{}, err
	}
	var c WorkspaceCatalog
	if err := json.Unmarshal(data, &c); err != nil {
		return WorkspaceCatalog{}, err
	}
	if err := c.validate(); err != nil {
		return WorkspaceCatalog{}, err
	}
	return c, nil
}

func (c WorkspaceCatalog) Save(dir string) error {
	if err := c.validate(); err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return fileio.SaveFile(filepath.Join(dir, "workspaces.json"), data)
}

// WorkspaceDir returns the legacy session directory for Default and an
// ID-keyed private subdirectory for a named workspace. IDs come from the catalog.
func WorkspaceDir(dir, id string) string {
	if id == DefaultWorkspaceID {
		return dir
	}
	return filepath.Join(dir, "workspaces", id)
}

// NewWorkspace allocates the private session directory for a new workspace.
func (c WorkspaceCatalog) NewWorkspace(dir, name, root string) (Workspace, error) {
	if name == "" || strings.ContainsAny(name, "\x00\r\n") {
		return Workspace{}, fmt.Errorf("enter a workspace name on one line")
	}
	for _, existing := range c.List() {
		if strings.EqualFold(existing.Name, name) {
			return Workspace{}, fmt.Errorf("workspace %q already exists", name)
		}
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Workspace{}, err
	}
	id := hex.EncodeToString(random[:])
	path := WorkspaceDir(dir, id)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return Workspace{}, err
	}
	if err := os.Mkdir(path, 0700); err != nil {
		return Workspace{}, err
	}
	if err := os.Mkdir(filepath.Join(path, "shadows"), 0700); err != nil {
		_ = os.Remove(path)
		return Workspace{}, err
	}
	// Publish the new directory to its parent before a durable catalog
	// entry can reference it.
	parent, err := os.Open(filepath.Dir(path))
	if err == nil {
		err = parent.Sync()
		_ = parent.Close()
	}
	if err != nil {
		_ = os.Remove(filepath.Join(path, "shadows"))
		_ = os.Remove(path)
		return Workspace{}, err
	}
	return Workspace{ID: id, Name: name, Root: root}, nil
}

func (c WorkspaceCatalog) validate() error {
	ids := map[string]bool{DefaultWorkspaceID: true}
	for i, workspace := range c.Named {
		if _, err := hex.DecodeString(workspace.ID); err != nil || len(workspace.ID) != 32 || ids[workspace.ID] {
			return fmt.Errorf("invalid workspace id %q", workspace.ID)
		}
		if workspace.Name == "" || workspace.Name != strings.TrimSpace(workspace.Name) ||
			strings.ContainsAny(workspace.Name, "\x00\r\n") || !filepath.IsAbs(workspace.Root) {
			return fmt.Errorf("invalid metadata for workspace %q", workspace.Name)
		}
		if strings.EqualFold(workspace.Name, "Default") {
			return fmt.Errorf("reserved workspace name %q", workspace.Name)
		}
		for _, earlier := range c.Named[:i] {
			if strings.EqualFold(workspace.Name, earlier.Name) {
				return fmt.Errorf("duplicate workspace name %q", workspace.Name)
			}
		}
		ids[workspace.ID] = true
	}
	if !ids[c.ActiveID] {
		return fmt.Errorf("unknown active workspace %q", c.ActiveID)
	}
	return nil
}
