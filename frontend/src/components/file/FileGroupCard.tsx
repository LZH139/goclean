import {Card, CardContent} from "@/components/ui/card.tsx";
import {Button} from "@/components/ui/button.tsx";
import {ScrollArea, ScrollBar} from "@/components/ui/scroll-area.tsx";
import {ChevronDown, Trash2} from "lucide-react";
import {cn} from "@/lib/utils.ts";
import {motion, AnimatePresence} from "framer-motion";
import {DirectoryTree} from "@/components/file/DirectoryTree.tsx";
import {FilePreview} from "./FilePreview";
import {FileGroup} from "@/types/file.ts";

interface FileGroupProps {
    group: FileGroup;
    onDeleteGroup: (id: number) => void;
    selectedFiles: Set<number>;
    onToggleFileSelection: (groupId: number, fileIndex: number) => void;
    isExpanded: boolean;
    onToggleExpansion: (groupId: number) => void;
}

export function FileGroupCard({
                                       group,
                                       onDeleteGroup,
                                       selectedFiles,
                                       onToggleFileSelection,
                                       isExpanded,
                                       onToggleExpansion
                                   }: FileGroupProps) {
    // Handle both data structures (FileInfos and files)
    const files = group.FileInfos;
    if (!files) return null;

    // Get all paths for the file tree
    const paths = files.map(file => file.path);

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
            <Card className="relative">
                <Button
                    variant="ghost"
                    size="sm"
                    className="absolute right-4 top-4 z-10 bg-white/90 backdrop-blur-sm hover:bg-red-100 hover:text-red-600 shadow-sm"
                    onClick={() => onDeleteGroup(group.id)}
                >
                    <Trash2 className="h-4 w-4"/>
                </Button>

                <CardContent className="p-4">
                    <ScrollArea className="w-full whitespace-nowrap pb-4">
                        <div className="flex w-max gap-4 p-4">
                            {files.map((file, index) => (
                                <FilePreview
                                    key={index}
                                    file={file}
                                    type={group.type}
                                    isSelected={selectedFiles.has(group.id * 1000 + index)}
                                    onToggleSelection={() => onToggleFileSelection(group.id, index)}
                                />
                            ))}
                        </div>
                        <ScrollBar orientation="horizontal"/>
                    </ScrollArea>

                    <Button
                        variant="ghost"
                        className="w-full justify-between mt-2"
                        onClick={() => onToggleExpansion(group.id)}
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
                                    <DirectoryTree paths={paths}/>
                                </div>
                            </motion.div>
                        )}
                    </AnimatePresence>
                </CardContent>
            </Card>
        </motion.div>
    );
}