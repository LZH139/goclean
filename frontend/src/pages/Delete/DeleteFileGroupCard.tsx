import {Card, CardContent} from "@/components/ui/card.tsx";
import {Button} from "@/components/ui/button.tsx";
import {ScrollArea, ScrollBar} from "@/components/ui/scroll-area.tsx";
import {ChevronDown,  RotateCcw, CheckSquare, Square, Trash2} from "lucide-react";
import {cn} from "@/lib/utils.ts";
import {motion, AnimatePresence} from "framer-motion";
import {DirectoryTree} from "@/components/file/DirectoryTree.tsx";
import {FilePreview} from "@/components/file/FilePreview";
import {FileGroup} from "@/types/file.ts";
import {useState} from "react";
import {formatFileSize} from "@/pages/untils/utils.tsx";

interface FileGroupProps {
    group: FileGroup;
    onDeleteGroup: (id: number) => void;
    selectionAlgorithm?: 'size' | 'nameLength' | 'none';
}

export function DeleteFileGroupCard({
                                        group,
                                        onDeleteGroup,
                                    }: FileGroupProps) {
    const [selectedFiles, setSelectedFiles] = useState<Set<number>>(new Set());
    const [isExpanded, setIsExpanded] = useState<boolean>(false);
    const [files, setFiles] = useState(group.fileInfos);
    const [isAllSelected, setIsAllSelected] = useState<boolean>(false);
    const [animationType, setAnimationType] = useState<'restore' | 'delete' | null>(null);

    const toggleFileSelection = (fileId: number) => {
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

    const handleSelectAll = () => {
        if (isAllSelected) {
            setSelectedFiles(new Set());
        } else {
            const allFileIds = new Set(files.map(file => file.id));
            setSelectedFiles(allFileIds);
        }
        setIsAllSelected(!isAllSelected);
    };

    const handleRestore = () => {
        setAnimationType('restore');
        const updatedFiles = files.filter(file => !selectedFiles.has(file.id));
        setFiles(updatedFiles);
        setSelectedFiles(new Set());
        setIsAllSelected(false);
        if (updatedFiles.length === 0) {
            onDeleteGroup(group.id);
        }
    };

    const handleDelete = () => {
        setAnimationType('delete');
        const updatedFiles = files.filter(file => !selectedFiles.has(file.id));
        setFiles(updatedFiles);
        setSelectedFiles(new Set());
        setIsAllSelected(false);
        if (updatedFiles.length === 0) {
            onDeleteGroup(group.id);
        }
    };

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
            <Card className="relative">
                <div className="absolute right-4 top-4 z-10 flex gap-2">
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={handleRestore}
                        disabled={selectedFiles.size === 0}
                        className="text-gray-600 hover:text-green-600"
                    >
                        <RotateCcw className="w-4 h-4 mr-1"/>
                    </Button>
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={handleSelectAll}
                        className="text-gray-600 hover:text-blue-600"
                    >
                        {isAllSelected ? (
                            <CheckSquare className="w-4 h-4 mr-1 text-blue-600"/>
                        ) : (
                            <Square className="w-4 h-4 mr-1"/>
                        )}
                    </Button>
                    <Button
                        variant="ghost"
                        size="sm"
                        onClick={handleDelete}
                        disabled={selectedFiles.size === 0}
                        className="text-gray-600 hover:text-red-600"
                    >
                        <Trash2 className="w-4 h-4 mr-1"/>
                    </Button>
                </div>
                <CardContent className="p-4">
                    <ScrollArea className="w-full whitespace-nowrap pb-4">
                        <div className="flex w-max gap-4 p-4">
                            <AnimatePresence mode="popLayout">
                                {files.map((file) => {
                                    const isSelected = selectedFiles.has(file.id);

                                    // Determine exit animation based on animation type and selection status
                                    let exitAnimation = {};

                                    if (animationType === 'restore' && isSelected) {
                                        // New restore animation with spring
                                        exitAnimation = {
                                            scale: 1.5,
                                            opacity: 0,
                                            transition: {
                                                scale: { type: "spring", stiffness: 100, damping: 15 },
                                                opacity: { duration: 0.5, ease: "easeOut" }
                                            }
                                        };
                                    } else if (animationType === 'delete' && isSelected) {
                                        // Original delete animation
                                        exitAnimation = {
                                            scale: 0.3,
                                            opacity: 0,
                                            rotate: 180,
                                            x: Math.random() * 100 - 50,
                                            y: Math.random() * 100 - 50,
                                            transition: {duration: 0.5, ease: "easeIn"}
                                        };
                                    } else {
                                        // Default exit animation
                                        exitAnimation = {
                                            y: -100,
                                            opacity: 0,
                                            rotate: -15,
                                            transition: {duration: 0.4, ease: "easeOut"}
                                        };
                                    }

                                    return (
                                        <motion.div
                                            key={file.id}
                                            className="w-48 h-48 overflow-hidden shrink-0"
                                            initial={{scale: 1, opacity: 1}}
                                            animate={{scale: 1, opacity: 1}}
                                            exit={exitAnimation}
                                            layout
                                            transition={{layout: {duration: 0.3, ease: "easeInOut"}}}
                                        >
                                            <FilePreview
                                                file={file}
                                                isSelected={isSelected}
                                                onToggleSelection={() => toggleFileSelection(file.id)}
                                            />
                                        </motion.div>
                                    );
                                })}
                            </AnimatePresence>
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