import {useState, useEffect} from "react";
import {Button} from "@/components/ui/button";
import {AnimatePresence} from "framer-motion";
import {FileGroupCard} from "../../components/file/FileGroupCard.tsx";
import {FileGroup} from "@/types/file.ts";
import {Header} from "@/components/file/Header.tsx";

export default function LargeFilePage() {
    const [selectedFiles, setSelectedFiles] = useState<Set<number>>(new Set());
    const [deletedGroups, setDeletedGroups] = useState<Set<number>>(new Set());
    const [fileGroups, setFileGroups] = useState<FileGroup[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string>("");
    const [feedback, setFeedback] = useState<{ type: "success" | "error"; message: string } | null>(null);

    // Fetch large files from the backend
    useEffect(() => {
        const fetchLargeFiles = async () => {
            try {
                setLoading(true);
                setError("");
                const response = await fetch("/api/large-files");

                if (!response.ok) {
                    throw new Error("Failed to fetch large files");
                }

                const {data, error} = await response.json();
                if (error) {
                    throw new Error(error);
                }

                setFileGroups(data || []);
            } catch (err) {
                setError(err instanceof Error ? err.message : "Error fetching large files");
                console.error(err);
            } finally {
                setLoading(false);
            }
        };

        fetchLargeFiles();
    }, []);


    const handleDeleteGroup = (groupId: number) => {
        setDeletedGroups(new Set(deletedGroups).add(groupId));
    };

    const handleConfirm = async () => {
        const selectedFileIds: number[] = [];

        fileGroups.forEach((group: FileGroup) => {
            group.fileInfos.forEach((file, index) => {
                const key = group.id * 1000 + index;
                if (selectedFiles.has(key)) {
                    selectedFileIds.push(file.id);
                }
            });
        });

        if (selectedFileIds.length === 0) {
            setFeedback({type: "error", message: "No files selected for deletion."});
            return;
        }

        try {
            const response = await fetch("/api/mark-for-deletion", {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
                body: JSON.stringify({fileIds: selectedFileIds}),
            });

            if (!response.ok) {
                throw new Error("Failed to mark files for deletion");
            }

            const result = await response.json();
            setFeedback({type: "success", message: result.message || "Files marked for deletion successfully."});

            // Clear selections and deleted groups
            setSelectedFiles(new Set());
            setDeletedGroups(new Set());
        } catch (err) {
            setFeedback({type: "error", message: "Error marking files for deletion. Please try again."});
            console.error(err);
        }
    };

    const showContent = !loading && !error && fileGroups.length > 0;
    const showEmptyMessage = !loading && !error && fileGroups.length === 0;

    return (

        <div className="min-h-screen flex flex-col">
            {/* Header */}
            <Header title={"Large Files"}/>


            <div className="container mx-auto p-6 relative min-h-screen">

                {loading && (
                    <div className="flex items-center justify-center h-64">
                        <p className="text-gray-500">Loading...</p>
                    </div>
                )}

                {error && (
                    <div className="flex items-center justify-center h-64">
                        <p className="text-red-500">{error}</p>
                    </div>
                )}

                {showEmptyMessage && (
                    <div className="flex items-center justify-center h-64">
                        <p className="text-gray-500">No files larger than 50MB found</p>
                    </div>
                )}

                {feedback && (
                    <p className={`text-center ${feedback.type === "success" ? "text-green-500" : "text-red-500"}`}>
                        {feedback.message}
                    </p>
                )}

                {showContent && (
                    <>
                        <div className="space-y-6">
                            <AnimatePresence>
                                {fileGroups
                                    .filter((group: FileGroup) => !deletedGroups.has(group.id))
                                    .map((group: FileGroup) => (
                                        <FileGroupCard
                                            key={group.id}
                                            group={group}
                                            onDeleteGroup={handleDeleteGroup}
                                            selectionAlgorithm={"none"}
                                            showTitle={true}
                                        />
                                    ))}
                            </AnimatePresence>
                        </div>

                        <div className="fixed bottom-6 right-6 flex flex-col gap-2">
                            <Button
                                variant="outline"
                                className="border-gray-300 text-gray-700 hover:bg-gray-100 hover:border-gray-400 px-4 py-1 text-sm font-medium transition-all duration-200 w-28"
                                onClick={handleConfirm}
                            >
                                Confirm
                            </Button>
                        </div>
                    </>
                )}
            </div>
        </div>
    );
}