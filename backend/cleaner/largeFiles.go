package cleaner

import (
	"fmt"
	"github.com/asdine/storm/v3/q"
	"sort"
	"strconv"
	"strings"

	"github.com/pterm/pterm"
	"goclean/db"
)

const (
	defaultLargeFileSizeMB = 100
)

// CleanLargeFiles identifies and allows marking large files as deleted in the database
func (gc *GoClean) CleanLargeFiles() {
	pterm.DefaultSection.Println("Large File Detection")

	// 获取数据库实例
	dbInstance, err := db.GetDB()
	if err != nil {
		pterm.Error.Printf("Failed to initialize database: %v\n", err)
		return
	}

	thresholdInput, _ := pterm.DefaultInteractiveTextInput.
		WithDefaultText(fmt.Sprintf("Enter size threshold in MB (default %dMB)", defaultLargeFileSizeMB)).
		Show()

	thresholdMB := defaultLargeFileSizeMB
	if thresholdInput != "" {
		if val, err := strconv.Atoi(thresholdInput); err == nil && val > 0 {
			thresholdMB = val
		} else {
			pterm.Warning.Println("Invalid input, using default threshold")
		}
	}

	thresholdBytes := int64(thresholdMB) * 1024 * 1024

	spinner, _ := pterm.DefaultSpinner.Start("Finding large files...")

	// 筛选出大文件
	var largeFiles []db.FileInfo
	err = dbInstance.DB().Select(q.Eq("IsDelete", false), q.Gt("Size", thresholdBytes)).Find(&largeFiles)
	if err != nil {
		pterm.Error.Printf("Failed to query files from database: %v\n", err)
		return
	}

	if len(largeFiles) == 0 {
		spinner.Warning(fmt.Sprintf("No files larger than %d MB found", thresholdMB))
		return
	}

	sort.Slice(largeFiles, func(i, j int) bool {
		return largeFiles[i].Size > largeFiles[j].Size
	})

	spinner.Success(fmt.Sprintf("Found %d files larger than %d MB", len(largeFiles), thresholdMB))

	// 创建树结构展示大文件
	treeNodes := []pterm.TreeNode{}
	for i, file := range largeFiles {
		fileNode := pterm.TreeNode{
			Text: fmt.Sprintf("#%d: %s", i+1, file.Path),
			Children: []pterm.TreeNode{
				{Text: fmt.Sprintf("Size: %s", formatSize(file.Size))},
				{Text: fmt.Sprintf("Modified: %s", file.ModTime.Format("2006-01-02 15:04:05"))},
			},
		}
		treeNodes = append(treeNodes, fileNode)
	}

	pterm.DefaultTree.WithRoot(pterm.TreeNode{
		Text:     "Large Files",
		Children: treeNodes,
	}).Render()

	pterm.Info.Println("\nSelect files to mark as deleted by entering their numbers separated by commas,")
	pterm.Info.Println("or type 'all' to review each file individually.")

	deleteInput, _ := pterm.DefaultInteractiveTextInput.
		WithDefaultText("Files to mark as deleted (e.g. 1,3,5 or 'all')").
		Show()

	filesToProcess := []int{}
	processAll := false

	if strings.ToLower(deleteInput) == "all" {
		processAll = true
	} else if deleteInput != "" {
		numbersStr := strings.Split(deleteInput, ",")
		for _, numStr := range numbersStr {
			num, err := strconv.Atoi(strings.TrimSpace(numStr))
			if err == nil && num > 0 && num <= len(largeFiles) {
				filesToProcess = append(filesToProcess, num-1) // 转换为索引
			}
		}
	}

	if !processAll && len(filesToProcess) == 0 {
		pterm.Warning.Println("No valid file numbers entered. Exiting large file cleanup.")
		return
	}

	// 确认操作
	shouldProceed, _ := pterm.DefaultInteractiveConfirm.
		WithDefaultText("Are you sure you want to mark the selected files as deleted?").
		WithDefaultValue(false).
		Show()

	if !shouldProceed {
		pterm.Warning.Println("Operation cancelled")
		return
	}

	deletedCount := 0
	deletedSize := int64(0)

	if processAll {
		// 逐个文件确认
		for i, file := range largeFiles {
			pterm.DefaultBox.WithTitle(fmt.Sprintf("File #%d", i+1)).Println(file.Path)
			pterm.Info.Printf("Size: %s, Modified: %s\n",
				formatSize(file.Size), file.ModTime.Format("2006-01-02 15:04:05"))

			shouldDelete, _ := pterm.DefaultInteractiveConfirm.
				WithDefaultText("Mark this file as deleted?").
				WithDefaultValue(false).
				Show()

			if shouldDelete {
				file.IsDelete = true
				err := dbInstance.DB().Save(&file)
				if err != nil {
					pterm.Error.Printf("Error marking file %s as deleted: %v\n", file.Path, err)
				} else {
					deletedCount++
					deletedSize += file.Size
					pterm.Success.Println("File marked as deleted.")
				}
			}
		}
	} else {
		// 批量处理选中的文件
		progressbar, _ := pterm.DefaultProgressbar.
			WithTotal(len(filesToProcess)).
			WithTitle("Marking files as deleted").
			Start()

		for _, idx := range filesToProcess {
			file := largeFiles[idx]
			file.IsDelete = true
			err := dbInstance.DB().Save(&file)
			if err != nil {
				pterm.Error.Printf("Error marking file %s as deleted: %v\n", file.Path, err)
			} else {
				deletedCount++
				deletedSize += file.Size
			}
			progressbar.Increment()
		}
		progressbar.Stop()
	}

	pterm.Success.Printf("Marked %d files as deleted, potentially freeing %s of disk space\n",
		deletedCount, formatSize(deletedSize))
	pterm.Success.Println("Large file cleanup complete. Note: Files are marked as deleted but not removed from the filesystem.")
}
