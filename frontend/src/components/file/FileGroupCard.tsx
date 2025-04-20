import {Card, CardContent} from "@/components/ui/card.tsx";
import {Button} from "@/components/ui/button.tsx";
import {ScrollArea, ScrollBar} from "@/components/ui/scroll-area.tsx";
import {ChevronDown, Trash2, X, Wand2} from "lucide-react";
import {cn} from "@/lib/utils.ts";
import {motion, AnimatePresence} from "framer-motion";
import {DirectoryTree} from "@/components/file/DirectoryTree.tsx";
import {FilePreview} from "./FilePreview";
import {FileGroup} from "@/types/file.ts";
import {useState} from "react";
import {Tooltip, TooltipContent, TooltipProvider, TooltipTrigger} from "@/components/ui/tooltip.tsx";
import {formatFileSize} from "@/pages/untils/utils.tsx";

interface FileGroupProps {
    group: FileGroup;
    onDeleteGroup: (id: number) => void;
    selectionAlgorithm?: 'size' | 'nameLength' | 'none'; // Add 'none' option
    showTitle?: boolean; // 新增属性
}

export function FileGroupCard({
                                  group,
                                  onDeleteGroup,
                                  selectionAlgorithm = 'size', // Default to size-based algorithm
                                  showTitle = false, // 默认显示标题
                              }: FileGroupProps) {
    // Manage selected files state within the component
    const [selectedFiles, setSelectedFiles] = useState<Set<string>>(new Set());
    const [isExpanded, setIsExpanded] = useState<boolean>(false);
    // State to manage the list of files, allowing deletion
    const [files, setFiles] = useState(group.fileInfos);

    // Function to toggle file selection
    const toggleFileSelection = (fileId: string) => {
        setSelectedFiles(prev => {
            const newSet = new Set(prev);
            if (newSet.has(fileId)) {
                newSet.delete(fileId);
            } else {
                newSet.add(fileId);
            }
            return newSet;
        });
    };

    // Function to handle auto-selection based on the chosen algorithm
    const handleAutoSelect = () => {
        if (selectionAlgorithm === 'none') {
            return; // Do nothing if algorithm is 'none'
        }

        if (selectedFiles.size > 0) {
            // If there are selected files, clear all selections
            setSelectedFiles(new Set());
            return;
        }

        const newSelected = new Set<string>();

        if (selectionAlgorithm === 'nameLength') {
            // Find the file with the longest name
            const longestNameFile = files.reduce((max, file) =>
                    file.name.length > max.name.length ? file : max,
                files[0]
            );
            // Select all files except the one with the longest name
            files.forEach(file => {
                if (file.id !== longestNameFile.id) {
                    newSelected.add(file.id);
                }
            });
        } else {
            // Find the file with the largest size
            const largestFile = files.reduce((max, file) =>
                    file.sizeInBytes > max.sizeInBytes ? file : max,
                files[0]
            );
            // Select all files except the one with the largest size
            files.forEach(file => {
                if (file.id !== largestFile.id) {
                    newSelected.add(file.id);
                }
            });
        }

        setSelectedFiles(newSelected);
    };

    // Function to handle delete button
    const handleDelete = () => {
        if (selectedFiles.size === 0) {
            return;
        }


        try {
            // Send deletion request to backend
            fetch("/api/mark-for-deletion", {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
                body: JSON.stringify({
                    fileIds: Array.from(selectedFiles),
                }),
            });

        } catch (error) {
            console.error("Error deleting files:", error);
            // Optionally show error to user
        }


        // Filter out the selected files
        const updatedFiles = files.filter(file => !selectedFiles.has(file.id));
        // Update the files state
        setFiles(updatedFiles);
        // Clear the selected files
        setSelectedFiles(new Set());

        setTimeout(() => {
            onDeleteGroup(group.id);
        }, 600);
    };

    // Determine delete button styling based on selections
    const hasSelectedFiles = selectedFiles.size > 0;
    const deleteButtonStyle = cn(
        "",
        hasSelectedFiles
            ? "text-red-600" // Base style when files are selected
            : "cursor-default" // Non-interactive state
    );

    const totalSizeInBytes = files.reduce((sum, file) => sum + (file.sizeInBytes || 0), 0);

    return (
        <motion.div
            key={group.id}
            initial={{x: 0, opacity: 1}}
            animate={{x: 0, opacity: 1}}
            exit={{
                x: "-100%",
                opacity: 0,
                transition: {duration: 0.5, ease: "easeInOut"},
            }}
            layout
            transition={{layout: {duration: 0.5, ease: "easeInOut"}}}
        >
            {showTitle && (
                <div className="mb-2 flex items-center gap-4">
                    <span className="text-xl font-semibold text-gray-800 uppercase">
                        {group.name}
                    </span>
                    <span className="text-sm text-gray-500">
                        {files.length} {files.length === 1 ? "file" : "files"}
                    </span>
                    <span className="text-sm text-gray-500">
                        {formatFileSize(totalSizeInBytes)}
                    </span>
                </div>
            )}


            <Card className="relative">
                <div className="absolute right-4 top-4 z-10 flex gap-2">
                    {selectionAlgorithm !== 'none' && ( // Conditionally render auto-select button
                        <TooltipProvider>
                            <Tooltip>
                                <TooltipTrigger asChild>
                                    <Button
                                        variant="ghost"
                                        size="sm"
                                        className="hover:bg-blue-100 hover:text-blue-600"
                                        onClick={handleAutoSelect}
                                    >
                                        <Wand2 className="h-4 w-4"/>
                                    </Button>
                                </TooltipTrigger>
                                <TooltipContent>
                                    {selectionAlgorithm === 'nameLength'
                                        ? "Select all except longest named file"
                                        : "Select all except largest file"}
                                </TooltipContent>
                            </Tooltip>
                        </TooltipProvider>
                    )}

                    <Button
                        variant="ghost"
                        size="sm"
                        className={cn(
                            deleteButtonStyle,
                            hasSelectedFiles && "hover:bg-red-200" // Only change background on hover
                        )}
                        onClick={handleDelete}
                        disabled={!hasSelectedFiles}
                    >
                        <Trash2 className="h-4 w-4 text-red-600"/> {/* Explicitly set icon color */}
                    </Button>

                    <Button
                        variant="ghost"
                        size="sm"
                        className="hover:bg-red-100 hover:text-red-600"
                        onClick={() => onDeleteGroup(group.id)}
                    >
                        <X className="h-4 w-4"/>
                    </Button>
                </div>

                <CardContent className="p-4">
                    <ScrollArea className="w-full whitespace-nowrap pb-4">
                        <div className="relative min-h-56 max-h-56 flex flex-wrap">
                            <div className="w-full flex gap-4 p-4">
                                <AnimatePresence mode="popLayout">
                                    {files.map((file) => (
                                        <motion.div
                                            key={file.id} // Use file.id for unique key
                                            className="w-48 h-48 overflow-hidden shrink-0 rounded-lg"
                                            initial={{scale: 1, opacity: 1}}
                                            animate={{scale: 1, opacity: 1}}
                                            exit={{
                                                scale: 0,
                                                opacity: 0,
                                                transition: {duration: 0.2, ease: "easeInOut"}
                                            }}
                                            layout // Enable layout animation for sliding effect
                                            transition={{layout: {duration: 0.3, ease: "easeInOut"}}}
                                        >
                                            <FilePreview
                                                file={file}
                                                isSelected={selectedFiles.has(file.id)}
                                                onToggleSelection={() => toggleFileSelection(file.id)}
                                            />
                                        </motion.div>
                                    ))}
                                </AnimatePresence>
                            </div>
                        </div>
                        <ScrollBar orientation="horizontal"/>
                    </ScrollArea>

                    <Button
                        variant="ghost"
                        className="w-full justify-between mt-2"
                        onClick={() => setIsExpanded(prev => !prev)}
                    >
                        <span className="text-sm">File locations</span>
                        <ChevronDown
                            className={cn(
                                "w-4 h-4 transition-transform",
                                isExpanded && "rotate-180"
                            )}
                        />
                    </Button>

                    <AnimatePresence>
                        {isExpanded && (
                            <motion.div
                                initial={{height: 0, opacity: 0}}
                                animate={{height: "auto", opacity: 1}}
                                exit={{height: 0, opacity: 0}}
                                transition={{duration: 0.3, ease: "easeInOut"}}
                                className="overflow-hidden"
                            >
                                <div className="mt-2 p-2 bg-gray-50 rounded-lg border">
                                    <DirectoryTree paths={files.map(file => file.path)}/>
                                </div>
                            </motion.div>
                        )}
                    </AnimatePresence>
                </CardContent>
            </Card>
        </motion.div>
    );
}