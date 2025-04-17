package cleaner

import (
	"fmt"
	"github.com/vitali-fedulov/images4"
	"goclean/db"
	"os"
	"path/filepath"
	"reflect"
	"runtime"

	"github.com/pterm/pterm"
)

// ImageHash stores file info and icon for efficient comparison
type ImageHash struct {
	File      db.FileInfo
	Icon      images4.IconT
	Processed bool
}

// Convert a db.FileInfo to cleaner.FileInfo
func dbFileInfoToCleanerFileInfo(dbFile db.FileInfo) FileInfo {
	return FileInfo{
		Path:    dbFile.Path,
		Size:    dbFile.Size,
		Name:    dbFile.Name,
		ModTime: dbFile.ModTime,
	}
}

// FindSimilarImages identifies similar images using the images4 package with single-process implementation
func (gc *GoClean) FindSimilarImages() {
	gc.SimilarImageGroups = [][]FileInfo{}

	// Initialize database
	dbInstance, err := db.GetDB()
	if err != nil {
		pterm.Error.Printf("Failed to initialize database: %v\n", err)
		return
	}

	// Pre-defined image extensions map for faster lookup
	imageExtensions := map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true,
		".gif": true, ".bmp": true, ".webp": true,
		".tiff": true, ".tif": true,
	}

	spinner, _ := pterm.DefaultSpinner.Start("Finding image files from database...")

	// Query all image files from database and filter those with valid icons
	var dbImageFiles []db.FileInfo
	for ext := range imageExtensions {
		var files []db.FileInfo
		err := dbInstance.DB().Find("Extension", ext, &files)
		if err != nil {
			continue
		}
		// Filter files to include only those with existing icons
		for _, f := range files {
			if !reflect.DeepEqual(f.Icon, images4.IconT{}) { // Check for non-empty icon
				dbImageFiles = append(dbImageFiles, f)
			}
		}
	}

	if len(dbImageFiles) == 0 {
		spinner.Fail("No image files with existing icons found in database.")
		return
	}

	spinner.Success(fmt.Sprintf("Found %d image files with icons in database", len(dbImageFiles)))

	// Process images sequentially
	imageHashes := make([]*ImageHash, len(dbImageFiles))

	progressbar, _ := pterm.DefaultProgressbar.
		WithTotal(len(dbImageFiles)).
		WithTitle("Analyzing images").
		Start()

	// Process each image
	for i, file := range dbImageFiles {
		imageHashes[i] = &ImageHash{
			File:      file,
			Icon:      file.Icon,
			Processed: false,
		}
		progressbar.Increment()

		// Run garbage collection occasionally to free memory
		if i > 0 && i%500 == 0 {
			runtime.GC()
		}
	}

	progressbar.Stop()

	spinner, _ = pterm.DefaultSpinner.Start("Grouping similar images...")

	// Group similar images using a sequential algorithm
	dbGroups := [][]db.FileInfo{}

	for i := 0; i < len(imageHashes); i++ {
		if imageHashes[i] == nil || imageHashes[i].Processed {
			continue
		}

		group := []db.FileInfo{imageHashes[i].File}
		imageHashes[i].Processed = true

		// Check for similar images
		for j := i + 1; j < len(imageHashes); j++ {
			if imageHashes[j] == nil || imageHashes[j].Processed {
				continue
			}

			if images4.Similar(imageHashes[i].Icon, imageHashes[j].Icon) {
				group = append(group, imageHashes[j].File)
				imageHashes[j].Processed = true
			}
		}

		// Only add groups with multiple images
		if len(group) > 1 {
			dbGroups = append(dbGroups, group)
		}

		// Run garbage collection occasionally to free memory
		if i > 0 && i%100 == 0 {
			runtime.GC()
		}
	}

	// Convert from db.FileInfo to cleaner.FileInfo
	for _, dbGroup := range dbGroups {
		group := make([]FileInfo, len(dbGroup))
		for i, dbFile := range dbGroup {
			group[i] = dbFileInfoToCleanerFileInfo(dbFile)
		}
		gc.SimilarImageGroups = append(gc.SimilarImageGroups, group)
	}

	if len(gc.SimilarImageGroups) == 0 {
		spinner.Warning("No similar images found.")
	} else {
		spinner.Success(fmt.Sprintf("Found %d groups of similar images", len(gc.SimilarImageGroups)))
	}
}

// CleanSimilarImages handles similar image detection and cleanup
func (gc *GoClean) CleanSimilarImages() {
	pterm.DefaultSection.Println("Similar Image Detection")

	gc.FindSimilarImages()

	if len(gc.SimilarImageGroups) == 0 {
		return
	}

	err := os.MkdirAll(gc.SimilarImagesDir, 0755)
	if err != nil {
		pterm.Error.Printf("Error creating directory %s: %v\n", gc.SimilarImagesDir, err)
		return
	}

	// Map to store the relationship between original paths and copied files
	originalPathToDestPath := make(map[string]string)

	// Initialize database
	dbInstance, err := db.GetDB()
	if err != nil {
		pterm.Error.Printf("Failed to initialize database: %v\n", err)
		return
	}

	// Get all files from database once to avoid multiple queries
	var allDBFiles []db.FileInfo
	err = dbInstance.DB().All(&allDBFiles)
	if err != nil {
		pterm.Error.Printf("Failed to query files from database: %v\n", err)
		return
	}

	// Create a path to ID lookup map
	pathToDBFile := make(map[string]db.FileInfo)
	for _, dbFile := range allDBFiles {
		pathToDBFile[dbFile.Path] = dbFile
	}

	progressbar, _ := pterm.DefaultProgressbar.
		WithTotal(len(gc.SimilarImageGroups)).
		WithTitle("Copying image groups for review").
		Start()

	// Copy files sequentially
	for i, group := range gc.SimilarImageGroups {
		for j, file := range group {
			destFilename := fmt.Sprintf("group%d_image%d_%s", i+1, j+1, file.Name)
			destPath := filepath.Join(gc.SimilarImagesDir, destFilename)

			// Save the mapping between original path and destination path
			originalPathToDestPath[file.Path] = destPath

			err := CopyFile(file.Path, destPath)
			if err != nil {
				pterm.Error.Printf("Error copying file %s to %s: %v\n", file.Path, destPath, err)
			}
		}
		progressbar.Increment()
	}

	progressbar.Stop()

	pterm.Info.Printf("\nSimilar images have been copied to %s\n", gc.SimilarImagesDir)
	pterm.Info.Println("Please review the images in this directory and delete the ones you don't need.")

	// Show confirmation prompt
	shouldProceed, _ := pterm.DefaultInteractiveConfirm.
		WithDefaultText("Have you reviewed the images and ready to proceed with marking files for deletion?").
		WithDefaultValue(false).
		Show()

	spinner, _ := pterm.DefaultSpinner.Start("Marking files for deletion...")

	if shouldProceed {
		// Get all files in the review directory
		reviewFiles, err := filepath.Glob(filepath.Join(gc.SimilarImagesDir, "*"))
		if err != nil {
			spinner.Fail(fmt.Sprintf("Error reading review directory: %v", err))
			return
		}

		// Create a set of kept files (files not deleted by user)
		keptFiles := make(map[string]bool)
		for _, file := range reviewFiles {
			keptFiles[file] = true
		}

		// Count for tracking progress
		markedCount := 0

		// Process each file that was originally copied
		for originalPath, destPath := range originalPathToDestPath {
			// If the file was deleted from the review directory, mark it for deletion in DB
			if !keptFiles[destPath] {
				// Get the database record for this file
				if dbFile, ok := pathToDBFile[originalPath]; ok {
					// Mark as deleted
					dbFile.IsDelete = true
					err = dbInstance.DB().Update(&dbFile)
					if err != nil {
						pterm.Error.Printf("Error marking file %s as deleted: %v\n", originalPath, err)
					} else {
						markedCount++
					}
				}
			}
		}

		// Remove the check-similarity directory
		err = os.RemoveAll(gc.SimilarImagesDir)
		if err != nil {
			spinner.Fail(fmt.Sprintf("Error removing directory %s: %v", gc.SimilarImagesDir, err))
			return
		}

		if markedCount > 0 {
			spinner.Success(fmt.Sprintf("Marked %d files for deletion and removed %s directory", markedCount, gc.SimilarImagesDir))
		} else {
			spinner.Info(fmt.Sprintf("No files were marked for deletion, removed %s directory", gc.SimilarImagesDir))
		}
	} else {
		// Remove the check-similarity directory even if operation is cancelled
		err = os.RemoveAll(gc.SimilarImagesDir)
		if err != nil {
			spinner.Fail(fmt.Sprintf("Error removing directory %s: %v", gc.SimilarImagesDir, err))
			return
		}
		spinner.Warning(fmt.Sprintf("Operation cancelled, removed %s directory", gc.SimilarImagesDir))
	}

	pterm.Success.Println("Similar image cleanup complete")
}
