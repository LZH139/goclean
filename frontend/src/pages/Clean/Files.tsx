import {useState, useEffect} from "react";
import {useLocation} from "react-router-dom";
import {FilePreview} from "../../components/file/FilePreview.tsx";
import {FileInfo} from "@/types/file.ts";
import {Header} from "../../components/file/Header";
import {Trash2} from "lucide-react";
import {Button} from "@/components/ui/button.tsx";
import {cn} from "@/lib/utils.ts";
import {motion, AnimatePresence} from "framer-motion";

export default function FilesPage() {
    const [selectedFiles, setSelectedFiles] = useState<Set<string>>(new Set());
    const [files, setFiles] = useState<FileInfo[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string>("");
    const [feedback] = useState<{ type: "success" | "error"; message: string } | null>(null);
    const location = useLocation();
    const {extension} = location.state || {};

    useEffect(() => {
        const fetchFiles = async () => {
            if (!extension) {
                setFiles([]);
                setLoading(false);
                return;
            }

            try {
                setLoading(true);
                setError("");
                const response = await fetch("/api/files-by-type", {
                    method: "POST",
                    headers: {
                        "Content-Type": "application/json",
                    },
                    body: JSON.stringify({fileType: extension}),
                });

                if (!response.ok) {
                    throw new Error("Failed to fetch files");
                }

                const {data, error} = await response.json();
                if (error) {
                    throw new Error(error);
                }

                setFiles(data || []);
            } catch (err) {
                setError(err instanceof Error ? err.message : "Error fetching files");
                console.error(err);
            } finally {
                setLoading(false);
            }
        };

        fetchFiles();
    }, [extension]);

    const toggleFileSelection = (fileId: string) => {
        const newSelected = new Set(selectedFiles);
        if (newSelected.has(fileId)) {
            newSelected.delete(fileId);
        } else {
            newSelected.add(fileId);
        }
        setSelectedFiles(newSelected);
    };

    const handleDelete = async () => {
        if (selectedFiles.size === 0) return;

        try {
            await fetch("/api/mark-for-deletion", {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
                body: JSON.stringify({
                    fileIds: Array.from(selectedFiles),
                }),
            });

            // Filter out deleted files
            setFiles(files.filter(file => !selectedFiles.has(file.id)));
            setSelectedFiles(new Set());
        } catch (error) {
            console.error("Error deleting files:", error);
            setError("Failed to delete files");
        }
    };

    const showContent = !loading && !error && files.length > 0;
    const showEmptyMessage = !loading && !error && files.length === 0;
    const pageTitle = extension ? `${extension.toUpperCase()} Files` : "Files";
    const hasSelectedFiles = selectedFiles.size > 0;

    return (
        <div className="min-h-screen flex flex-col">
            {/* Header */}
            <Header title={pageTitle}>
                {hasSelectedFiles && (
                    <Button
                        variant="ghost"
                        size="sm"
                        className={cn(
                            "text-red-600 hover:bg-red-200",
                            !hasSelectedFiles && "cursor-default"
                        )}
                        onClick={handleDelete}
                    >
                        <Trash2 className="h-4 w-4 text-red-600"/>
                    </Button>
                )}
            </Header>

            {/* Content Area */}
            <div className="flex-1 w-full flex flex-col items-center pt-4">
                {loading && (
                    <div className="flex-1 flex items-center justify-center">
                        <p className="text-gray-500">Loading...</p>
                    </div>
                )}

                {error && (
                    <div className="flex-1 flex items-center justify-center">
                        <p className="text-red-500">{error}</p>
                    </div>
                )}

                {showEmptyMessage && (
                    <div className="flex-1 flex items-center justify-center">
                        <p className="text-gray-500">No {extension} files found</p>
                    </div>
                )}

                {feedback && (
                    <p
                        className={`text-center ${
                            feedback.type === "success" ? "text-green-500" : "text-red-500"
                        } mb-4`}
                    >
                        {feedback.message}
                    </p>
                )}

                {showContent && (
                    <div className="w-full">
                        <div
                            className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 justify-items-center">
                            <AnimatePresence>
                                {files.map((file) => (
                                    <motion.div
                                        key={file.id}
                                        className="w-full aspect-square"
                                        initial={{scale: 1, opacity: 1}}
                                        animate={{scale: 1, opacity: 1}}
                                        exit={{
                                            scale: 0,
                                            opacity: 0,
                                            transition: {duration: 0.2, ease: "easeInOut"},
                                        }}
                                        layout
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
                )}
            </div>
        </div>
    );
}