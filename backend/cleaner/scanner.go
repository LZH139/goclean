package cleaner

import (
	"fmt"
	"github.com/asdine/storm/v3"
	"github.com/vitali-fedulov/images4"
	"goclean/db"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pterm/pterm"
)

// ScanDirectory recursively scans all files in the directory, clears the database, and stores file metadata
func (gc *GoClean) ScanDirectory() error {
	// Initialize database
	dbInstance, err := db.GetDB()
	if err != nil {
		return fmt.Errorf("failed to initialize database: %v", err)
	}

	// Clear the database by dropping the FileInfo bucket
	err = dbInstance.Clean()
	if err != nil && err != storm.ErrNotFound {
		return fmt.Errorf("failed to clear database: %v", err)
	}

	// First pass: count total files for progress bar
	fileCount := 0
	spinnerInfo, _ := pterm.DefaultSpinner.Start("Counting files...")

	err = filepath.Walk(gc.RootDir, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			fileCount++
		}
		return nil
	})
	if err != nil {
		spinnerInfo.Fail(fmt.Sprintf("Error counting files: %v", err))
		return err
	}

	spinnerInfo.Success(fmt.Sprintf("Found %d files to scan", fileCount))

	// Create progress bar
	progressbar, _ := pterm.DefaultProgressbar.WithTotal(fileCount).WithTitle("Scanning and storing files").Start()

	// Image extensions for icon generation
	imageExtensions := map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true,
		".gif": true, ".bmp": true, ".webp": true,
		".tiff": true, ".tif": true,
	}

	// Track the next ID
	var nextID int = 1

	err = filepath.Walk(gc.RootDir, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if !info.IsDir() {
			// Update file types statistics
			ext := strings.ToLower(filepath.Ext(path))
			if ext == "" {
				ext = "(no extension)"
			}
			if _, exists := gc.FileTypes[ext]; !exists {
				gc.FileTypes[ext] = &FileType{
					Extension: ext,
					Count:     0,
					TotalSize: 0,
				}
			}
			gc.FileTypes[ext].Count++
			gc.FileTypes[ext].TotalSize += info.Size()
			gc.TotalSize += info.Size()

			// Calculate file hash
			hash, err := calculateFileHash(path)
			if err != nil {
				pterm.Error.Printf("Error calculating hash for %s: %v\n", path, err)
				hash = "" // Store empty hash if calculation fails
			}

			// Generate icon for image files
			var icon images4.IconT
			if imageExtensions[ext] {
				img, err := images4.Open(path)
				if err == nil {
					icon = images4.Icon(img)
					img = nil // Release image to help with GC
				} else {
					pterm.Warning.Printf("Failed to generate icon for %s: %v\n", path, err)
				}
			}

			// Create FileInfo struct
			fileInfo := db.FileInfo{
				ID:        nextID,
				Name:      info.Name(),
				Size:      info.Size(),
				Extension: ext,
				Path:      path,
				Hash:      hash,
				Icon:      icon,
				ModTime:   info.ModTime(),
				IsDelete:  false,
			}

			// Increment ID
			nextID++

			// Store in database
			err = dbInstance.DB().Save(&fileInfo)
			if err != nil {
				pterm.Error.Printf("Error saving file %s to database: %v\n", path, err)
			}

			// Add file to in-memory list
			gc.Files = append(gc.Files, FileInfo{
				Path:    path,
				Size:    info.Size(),
				Name:    info.Name(),
				ModTime: info.ModTime(),
			})

			// Update progress bar
			progressbar.Increment()
		}
		return nil
	})

	progressbar.Stop()
	if err != nil {
		pterm.Error.Printf("Error scanning directory: %v\n", err)
		return err
	}

	pterm.Success.Println("Directory scan and database storage complete")
	return nil
}

// ShowFileStats displays statistics about scanned files from the database
func (gc *GoClean) ShowFileStats() {
	pterm.DefaultSection.Println("File Distribution Stats")

	// Initialize database
	dbInstance, err := db.GetDB()
	if err != nil {
		pterm.Error.Printf("Failed to initialize database: %v\n", err)
		return
	}

	// Query all FileInfo records
	var fileInfos []db.FileInfo
	err = dbInstance.DB().All(&fileInfos)
	if err != nil {
		pterm.Error.Printf("Failed to query files from database: %v\n", err)
		return
	}

	// Calculate total files and total size
	totalFiles := len(fileInfos)
	var totalSize int64
	for _, file := range fileInfos {
		totalSize += file.Size
	}

	// Display total files and size
	pterm.Info.Printf("Total files: %d\n", totalFiles)
	pterm.Info.Printf("Total size: %s\n", formatSize(totalSize))

	// Aggregate file type statistics
	fileTypes := make(map[string]*FileType)
	for _, file := range fileInfos {
		ext := file.Extension
		if ext == "" {
			ext = "(no extension)"
		}
		if _, exists := fileTypes[ext]; !exists {
			fileTypes[ext] = &FileType{
				Extension: ext,
				Count:     0,
				TotalSize: 0,
			}
		}
		fileTypes[ext].Count++
		fileTypes[ext].TotalSize += file.Size
	}

	// Convert file types to slice for sorting
	fileTypeSlice := make([]*FileType, 0, len(fileTypes))
	for _, ft := range fileTypes {
		fileTypeSlice = append(fileTypeSlice, ft)
	}

	// Sort by total size in descending order
	sort.Slice(fileTypeSlice, func(i, j int) bool {
		return fileTypeSlice[i].TotalSize > fileTypeSlice[j].TotalSize
	})

	// Create data for pterm table
	tableData := [][]string{
		{"Extension", "Files", "Size", "Percentage"},
	}

	for _, ft := range fileTypeSlice {
		percentage := 0.0
		if totalSize > 0 {
			percentage = float64(ft.TotalSize) / float64(totalSize) * 100
		}
		tableData = append(tableData, []string{
			ft.Extension,
			strconv.Itoa(ft.Count),
			formatSize(ft.TotalSize),
			fmt.Sprintf("%.1f%%", percentage),
		})
	}

	// Render the table
	pterm.DefaultTable.WithHasHeader().WithData(tableData).Render()
}

// MainMenu displays the main menu
func (gc *GoClean) MainMenu() {
	for {
		options := []string{
			"Scan directory",
			"Clean identical files",
			"Clean similar images",
			"Clean large files",
			"Exit & Delete",
		}

		option, _ := pterm.DefaultInteractiveSelect.
			WithOptions(options).
			WithDefaultText("Please select an option").
			WithMaxHeight(7).
			Show()

		switch option {
		case "Scan directory":
			err := gc.ScanDirectory()
			if err != nil {
				pterm.Error.Printf("Error scanning directory: %v\n", err)
				return
			}
			gc.ShowFileStats()
		case "Clean identical files":
			gc.CleanIdenticalFiles()
		case "Clean similar images":
			gc.CleanSimilarImages()
		case "Clean large files":
			gc.CleanLargeFiles()
		case "Exit & Delete":
			if err := gc.confirmAndDelete(); err != nil {
				return
			}
			pterm.Success.Println("Exiting application. Goodbye!")
			return
		default:
			pterm.Error.Println("Invalid option, please try again.")
		}
	}
}

func (gc *GoClean) confirmAndDelete() error {
	dbInstance, err := db.GetDB()
	if err != nil {
		pterm.Error.Printf("Failed to initialize database: %v\n", err)
		return err
	}

	var filesToDelete []db.FileInfo
	err = dbInstance.DB().Find("IsDelete", true, &filesToDelete)
	if err != nil && err != storm.ErrNotFound {
		pterm.Error.Printf("Failed to query deletable files: %v\n", err)
		return err
	}

	if len(filesToDelete) == 0 {
		pterm.Info.Println("No files marked for deletion")
		return nil
	}

	pterm.DefaultSection.Println("The following files will be permanently deleted:")
	tableData := [][]string{{"Path", "Size", "Last Modified"}}
	for _, f := range filesToDelete {
		tableData = append(tableData, []string{
			f.Path,
			formatSize(f.Size),
			f.ModTime.Format("2006-01-02 15:04:05"),
		})
	}
	pterm.DefaultTable.WithHasHeader().WithData(tableData).Render()

	confirm, _ := pterm.DefaultInteractiveConfirm.
		WithDefaultText(fmt.Sprintf("Confirm permanent deletion of %d files?", len(filesToDelete))).
		WithDefaultValue(false).
		Show()

	if !confirm {
		pterm.Warning.Println("Deletion canceled")
		return nil
	}

	successCount := 0
	failedFiles := make(map[string]string)

	progressbar, _ := pterm.DefaultProgressbar.
		WithTotal(len(filesToDelete)).
		WithTitle("Deleting files...").
		Start()

	for _, f := range filesToDelete {
		if err := os.Remove(f.Path); err != nil {
			failedFiles[f.Path] = err.Error()
		} else {
			successCount++
			if err := dbInstance.DB().DeleteStruct(&f); err != nil {
				pterm.Error.Printf("Failed to delete database record: %s - %v\n", f.Path, err)
			}
		}
		progressbar.Increment()
	}

	pterm.DefaultSection.Println("Deletion completed")
	pterm.Info.Printf("Successfully deleted files: %d\n", successCount)

	if len(failedFiles) > 0 {
		pterm.Warning.Printf("Failed to delete %d files:\n", len(failedFiles))
		failedTable := [][]string{{"File Path", "Error Reason"}}
		for path, reason := range failedFiles {
			failedTable = append(failedTable, []string{path, reason})
		}
		pterm.DefaultTable.WithData(failedTable).Render()
	}

	return nil
}
