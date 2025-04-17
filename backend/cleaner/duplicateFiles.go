package cleaner

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/asdine/storm/v3"
	"github.com/pterm/pterm"
	"goclean/db"
)

// CleanIdenticalFiles finds and marks duplicate files in the database
func (gc *GoClean) CleanIdenticalFiles() {
	pterm.DefaultSection.Println("Finding Duplicate Files")

	spinner, _ := pterm.DefaultSpinner.Start("Finding duplicate files...")
	if err := gc.findDuplicates(); err != nil {
		spinner.Fail(fmt.Sprintf("Duplicate search failed: %v", err))
		return
	}
	spinner.Success("Duplicate file search complete")

	if len(gc.DuplicateGroups) == 0 {
		pterm.Warning.Println("No duplicate files found.")
		return
	}

	groupIds := make([]string, 0, len(gc.DuplicateGroups))
	for hash := range gc.DuplicateGroups {
		groupIds = append(groupIds, hash)
	}

	sort.Slice(groupIds, func(i, j int) bool {
		return gc.DuplicateGroups[groupIds[i]][0].Size > gc.DuplicateGroups[groupIds[j]][0].Size
	})

	pterm.Success.Printf("Found %d groups of duplicate files\n\n", len(groupIds))

	// Display groups
	for i, hash := range groupIds {
		files := gc.DuplicateGroups[hash]
		leveledList := pterm.LeveledList{
			{Level: 0, Text: fmt.Sprintf("Group #%d", i+1)},
		}
		for _, file := range files {
			fileInfo := fmt.Sprintf("%s (%s, Modified: %s)",
				file.Path, formatSize(file.Size), file.ModTime.Format("2006-01-02"))
			leveledList = append(leveledList, pterm.LeveledListItem{Level: 1, Text: fileInfo})
		}
		pterm.DefaultTree.WithRoot(pterm.NewTreeFromLeveledList(leveledList)).Render()
	}

	// Get user input for groups to preserve
	input, _ := pterm.DefaultInteractiveTextInput.WithDefaultText("Groups to preserve (e.g. 1,3,5)").Show()

	preserveGroups := make(map[int]bool)
	if input != "" {
		for _, gs := range strings.Split(input, ",") {
			if groupNum, err := strconv.Atoi(strings.TrimSpace(gs)); err == nil {
				preserveGroups[groupNum-1] = true // Convert to 0-based index
			}
		}
	}

	// Confirmation
	proceed, _ := pterm.DefaultInteractiveConfirm.
		WithDefaultText("Mark duplicates for deletion?").
		Show()
	if !proceed {
		pterm.Warning.Println("Operation cancelled")
		return
	}

	// Initialize database
	dbInstance, err := db.GetDB()
	if err != nil {
		pterm.Error.Printf("Database error: %v\n", err)
		return
	}

	totalFiles := 0
	for i, hash := range groupIds {
		if preserveGroups[i] {
			continue
		}
		totalFiles += len(gc.DuplicateGroups[hash]) - 1
	}

	progressbar, _ := pterm.DefaultProgressbar.
		WithTotal(totalFiles).
		WithTitle("Marking duplicates").
		Start()

	markedCount := 0
	freedSpace := int64(0)

	// Process each group
	for i, hash := range groupIds {
		if preserveGroups[i] {
			continue
		}

		files := gc.DuplicateGroups[hash]
		if len(files) < 2 {
			continue
		}

		// Find the file to keep (longest name)
		keepIndex := 0
		for j := 1; j < len(files); j++ {
			if len(files[j].Name) > len(files[keepIndex].Name) {
				keepIndex = j
			}
		}

		// Mark others for deletion
		for j, file := range files {
			if j == keepIndex {
				continue
			}

			// Update database record
			var dbFile db.FileInfo
			if err := dbInstance.DB().One("Path", file.Path, &dbFile); err != nil {
				pterm.Warning.Printf("File not found in DB: %s\n", file.Path)
				continue
			}

			dbFile.IsDelete = true
			if err := dbInstance.DB().Update(&dbFile); err != nil {
				pterm.Error.Printf("Update failed for %s: %v\n", file.Path, err)
			} else {
				markedCount++
				freedSpace += file.Size
				progressbar.Increment()
				pterm.Info.Println("Marked for deletion:", file.Path)
			}
		}
	}

	progressbar.Stop()
	pterm.Success.Printf("Marked %d files for deletion, reclaiming %s space\n",
		markedCount, formatSize(freedSpace))
}

// findDuplicates groups files by hash from database
func (gc *GoClean) findDuplicates() error {
	gc.DuplicateGroups = make(map[string][]FileInfo)

	dbInstance, err := db.GetDB()
	if err != nil {
		return fmt.Errorf("database error: %v", err)
	}

	var dbFiles []db.FileInfo
	if err := dbInstance.DB().Find("IsDelete", false, &dbFiles); err != nil && err != storm.ErrNotFound {
		return err
	}

	// Group by hash
	hashGroups := make(map[string][]FileInfo)
	for _, dbFile := range dbFiles {
		if dbFile.Hash == "" {
			continue
		}
		hashGroups[dbFile.Hash] = append(hashGroups[dbFile.Hash], FileInfo{
			Path:    dbFile.Path,
			Size:    dbFile.Size,
			Name:    dbFile.Name,
			ModTime: dbFile.ModTime,
			Hash:    dbFile.Hash,
		})
	}

	// Filter groups with duplicates
	for hash, group := range hashGroups {
		if len(group) > 1 {
			gc.DuplicateGroups[hash] = group
		}
	}

	return nil
}
