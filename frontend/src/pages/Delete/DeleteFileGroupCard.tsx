import {Card, CardContent} from "@/components/ui/card.tsx";
import {Button} from "@/components/ui/button.tsx";
import {ScrollArea, ScrollBar} from "@/components/ui/scroll-area.tsx";
import {ChevronDown, RotateCcw, CheckSquare, Square, Trash2} from "lucide-react";
import {cn} from "@/lib/utils.ts";
import {motion, AnimatePresence} from "framer-motion";
import {DirectoryTree} from "@/components/file/DirectoryTree.tsx";
import {FilePreview} from "@/components/file/FilePreview";
import {FileGroup} from "@/types/file.ts";
import {useState, useEffect} from "react";
import {formatFileSize} from "@/pages/untils/utils.tsx";
import {FilePreviewModal} from "../../components/preview/FilePreviewModal.tsx";

interface FileGroupProps {
    group: FileGroup;
    onDeleteGroup: (id: number) => void;
}

export function DeleteFileGroupCard({
                                        group,
                                        onDeleteGroup,
                                    }: FileGroupProps) {
    const [selectedFiles, setSelectedFiles] = useState<Set<number>>(new Set());
    const [isExpanded, setIsExpanded] = useState<boolean>(false);
    const [files, setFiles] = useState(group.fileInfos);
    const [isAllSelected, setIsAllSelected] = useState<boolean>(false);
    const [animationType, setAnimationType] = useState<'restore' | 'delete'>('restore');
    const [filesToRemove, setFilesToRemove] = useState<Set<number>>(new Set());
    const [showDeleteConfirm, setShowDeleteConfirm] = useState<boolean>(false);
    const [showModal, setShowModal] = useState<boolean>(false);
    const [previewIndex, setPreviewIndex] = useState<number>(0);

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

    const openModal = (index: number) => {
        setPreviewIndex(index);
        setShowModal(true);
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

    const handleRestore = async () => {
        if (selectedFiles.size === 0) return;

        try {
            const response = await fetch('/api/restore-files', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({
                    fileIds: Array.from(selectedFiles),
                }),
            });

            if (!response.ok) {
                const errorData = await response.json();
                throw new Error(errorData.error || 'Failed to restore files');
            }

            const data = await response.json();
            if (data.success) {
                setAnimationType('restore');
                setFilesToRemove(new Set(selectedFiles));
            } else {
                console.error('Restore failed:', data.message);
            }
        } catch (error) {
            console.error('Error restoring files:', error);
        }
    };

    const handleDelete = () => {
        setShowDeleteConfirm(true);
    };

    const confirmDelete = async () => {
        if (selectedFiles.size === 0) return;

        try {
            const response = await fetch('/api/delete-files', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({
                    fileIds: Array.from(selectedFiles),
                }),
            });

            if (!response.ok) {
                const errorData = await response.json();
                throw new Error(errorData.error || 'Failed to delete files');
            }

            const data = await response.json();
            if (data.success) {
                setAnimationType('delete');
                setFilesToRemove(new Set(selectedFiles));
                setShowDeleteConfirm(false);
            } else {
                console.error('Delete failed:', data.message);
            }
        } catch (error) {
            console.error('Error deleting files:', error);
        }
    };

    const cancelDelete = () => {
        setShowDeleteConfirm(false);
    };

    useEffect(() => {
        if (filesToRemove.size > 0) {
            const updatedFiles = files.filter(file => !filesToRemove.has(file.id));

            const animationTimeout = setTimeout(() => {
                setFiles(updatedFiles);
                setSelectedFiles(prev => {
                    const newSelection = new Set(prev);
                    filesToRemove.forEach(id => newSelection.delete(id));
                    return newSelection;
                });
                setFilesToRemove(new Set());

                if (updatedFiles.length === 0) {
                    setTimeout(() => onDeleteGroup(group.id), 600);
                }
            }, 300);

            return () => clearTimeout(animationTimeout);
        }
    }, [filesToRemove, files, onDeleteGroup, group.id]);

    useEffect(() => {
        setIsAllSelected(selectedFiles.size > 0 && selectedFiles.size === files.length);
    }, [selectedFiles, files]);

    const totalSizeInBytes = files.reduce((sum, file) => sum + (file.sizeInBytes || 0), 0);

    const handleCloseModal = () => {
        setShowModal(false);
        setSelectedFiles(new Set()); // 重置选中状态
    };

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
                        <div className="relative min-h-56 max-h-56 flex flex-wrap">
                            <div className="w-full flex gap-4 p-4">
                                <AnimatePresence mode="popLayout">
                                    {files.map((file, index) => {
                                        const isSelected = selectedFiles.has(file.id);
                                        const isMarkedForRemoval = filesToRemove.has(file.id);

                                        let exitAnimation = {};
                                        if (isMarkedForRemoval) {
                                            if (animationType === 'restore') {
                                                exitAnimation = {
                                                    scale: 1.5,
                                                    opacity: 0,
                                                    transition: {
                                                        scale: {type: "spring", stiffness: 200, damping: 20},
                                                        opacity: {duration: 0.2, ease: "easeOut"}
                                                    }
                                                };
                                            } else {
                                                exitAnimation = {
                                                    scale: 0,
                                                    opacity: 0,
                                                    transition: {
                                                        scale: {type: "spring", stiffness: 200, damping: 20},
                                                        transition: {duration: 0.2, ease: "easeInOut"}
                                                    }
                                                };
                                            }
                                        }

                                        return (
                                            <motion.div
                                                key={file.id}
                                                layout
                                                transition={{
                                                    type: "spring",
                                                    stiffness: 300,
                                                    damping: 30,
                                                    opacity: {duration: 0.2}
                                                }}
                                                className="w-48 h-48 overflow-hidden shrink-0 rounded-xl"
                                                initial={{scale: 1, opacity: 1}}
                                                animate={{scale: 1, opacity: 1}}
                                                exit={exitAnimation}
                                            >
                                                <FilePreview
                                                    file={file}
                                                    isSelected={isSelected && !isMarkedForRemoval}
                                                    onToggleSelection={() => toggleFileSelection(file.id)}
                                                    onOpenModal={() => openModal(index)}
                                                />
                                            </motion.div>
                                        );
                                    })}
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
            <AnimatePresence>
                {showDeleteConfirm && (
                    <motion.div
                        className="fixed inset-0 bg-black/80 flex items-center justify-center z-50"
                        initial={{opacity: 0}}
                        animate={{opacity: 1}}
                        exit={{opacity: 0}}
                        transition={{duration: 0.2}}
                        onClick={cancelDelete}
                    >
                        <motion.div
                            className="bg-white rounded-lg p-6 max-w-sm w-full shadow-xl"
                            initial={{scale: 0.8, opacity: 0}}
                            animate={{scale: 1, opacity: 1}}
                            exit={{scale: 0.8, opacity: 0}}
                            transition={{duration: 0.2}}
                            onClick={(e) => e.stopPropagation()}
                        >
                            <h3 className="text-lg font-semibold text-gray-800 mb-2">
                                Confirm Delete
                            </h3>
                            <p className="text-sm text-gray-600 mb-6">
                                Are you sure you want to permanently
                                delete {selectedFiles.size} selected {selectedFiles.size === 1 ? "file" : "files"}?
                            </p>
                            <div className="flex justify-end gap-2">
                                <Button
                                    variant="outline"
                                    size="sm"
                                    onClick={cancelDelete}
                                    className="text-gray-600 hover:text-gray-800"
                                >
                                    Cancel
                                </Button>
                                <Button
                                    variant="destructive"
                                    size="sm"
                                    onClick={confirmDelete}
                                    className="bg-red-600 hover:bg-red-700 text-white"
                                >
                                    Delete
                                </Button>
                            </div>
                        </motion.div>
                    </motion.div>
                )}
            </AnimatePresence>
            {showModal && (
                <FilePreviewModal files={files} initialIndex={previewIndex} isOpen={showModal}
                                  onClose={handleCloseModal}/>
            )}
        </motion.div>
    );
}