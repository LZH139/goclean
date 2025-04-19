import {useState, useEffect} from "react";
import {AnimatePresence} from "framer-motion";
import {FileGroupCard} from "../../components/file/FileGroupCard.tsx";
import {FileGroup} from "@/types/file.ts";
import {Header} from "@/components/file/Header.tsx";

export default function SameFilePage() {
    const [fileGroups, setFileGroups] = useState<FileGroup[]>([]);
    const [deletedGroups, setDeletedGroups] = useState<Set<number>>(new Set());
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string>("");

    // Fetch duplicate file groups from the backend
    useEffect(() => {
        const fetchDuplicates = async () => {
            try {
                setLoading(true);
                setError("");
                const response = await fetch("/api/same-files", {
                    method: "GET",
                    headers: {
                        "Content-Type": "application/json",
                    },
                });

                if (!response.ok) {
                    throw new Error("Failed to fetch duplicate files");
                }

                const {data, error} = await response.json();
                if (error) {
                    throw new Error(error);
                }

                setFileGroups(data || []);
            } catch (err) {
                setError(err instanceof Error ? err.message : "Error fetching duplicate files");
                console.error(err);
            } finally {
                setLoading(false);
            }
        };

        fetchDuplicates();
    }, []);

    const handleDeleteGroup = (groupId: number) => {
        setDeletedGroups(new Set(deletedGroups).add(groupId));
    };


    const showContent = !loading && !error && fileGroups.length > 0;
    const showEmptyMessage = !loading && !error && fileGroups.length === 0;

    return (
        <div className="min-h-screen flex flex-col">
            {/* Header */}
            <Header title={"Same Files"}/>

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
                        <p className="text-gray-500">No same files found</p>
                    </div>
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
                                            selectionAlgorithm={"nameLength"}
                                        />
                                    ))}
                            </AnimatePresence>
                        </div>

                    </>
                )}
            </div>
        </div>
    );
}