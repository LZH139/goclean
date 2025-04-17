import {useState} from "react";
import {Button} from "@/components/ui/button";
import {AnimatePresence} from "framer-motion";
import {useNavigate} from "react-router-dom";
import {ArrowLeft} from "lucide-react";
import {FileGroupCard} from "../../components/file/FileGroupCard.tsx";
import {fakeFileGroups} from "../untils/fakeDatas.ts";
import {FileGroup} from "@/types/file.ts"; // Fixed typo in path


export default function SameFilePage() {
    const [selectedFiles, setSelectedFiles] = useState<Set<number>>(new Set());
    const [deletedGroups, setDeletedGroups] = useState<Set<number>>(new Set());
    const [expandedGroups, setExpandedGroups] = useState<Set<number>>(new Set());
    const navigate = useNavigate();

    const toggleFileSelection = (groupId: number, fileIndex: number) => {
        const newSelected = new Set(selectedFiles);
        const key = groupId * 1000 + fileIndex;
        if (newSelected.has(key)) {
            newSelected.delete(key);
        } else {
            newSelected.add(key);
        }
        setSelectedFiles(newSelected);
    };

    const toggleGroupExpansion = (groupId: number) => {
        const newExpanded = new Set(expandedGroups);
        if (newExpanded.has(groupId)) {
            newExpanded.delete(groupId);
        } else {
            newExpanded.add(groupId);
        }
        setExpandedGroups(newExpanded);
    };

    const handleDeleteGroup = (groupId: number) => {
        setDeletedGroups(new Set(deletedGroups).add(groupId));
    };

    const handleAutoSelect = () => {
        const newSelected = new Set<number>();
        fakeFileGroups.forEach((group: FileGroup) => {
            if (!deletedGroups.has(group.id)) {
                // Find all indices with the longest filename
                const maxLength = Math.max(...group.FileInfos.map((file) => file.name.length));
                const longestIndices = group.FileInfos
                    .map((file, index) => ({file, index}))
                    .filter(({file}) => file.name.length === maxLength)
                    .map(({index}) => index);

                // Randomly select one index from the longest filenames
                const keepIndex = longestIndices[Math.floor(Math.random() * longestIndices.length)];

                // Select all files except the one to keep
                group.FileInfos.forEach((_, index) => {
                    if (index !== keepIndex) {
                        newSelected.add(group.id * 1000 + index);
                    }
                });
            }
        });
        setSelectedFiles(newSelected);
    };

    const handleConfirm = () => {
        console.log("Confirmed selections:", Array.from(selectedFiles));
    };

    return (
        <div className="container mx-auto p-6 relative">
            <Button
                variant="ghost"
                size="sm"
                className="absolute left-4 top-4 text-gray-600 hover:text-gray-800"
                onClick={() => navigate("/")}
            >
                <ArrowLeft className="h-5 w-5"/>
            </Button>

            <h1 className="text-3xl font-bold mb-6 text-center">Similar Files</h1>

            <div className="space-y-6">
                <AnimatePresence>
                    {fakeFileGroups
                        .filter((group: FileGroup) => !deletedGroups.has(group.id))
                        .map((group: FileGroup) => (
                            <FileGroupCard
                                key={group.id}
                                group={group}
                                onDeleteGroup={handleDeleteGroup}
                                selectedFiles={selectedFiles}
                                onToggleFileSelection={toggleFileSelection}
                                isExpanded={expandedGroups.has(group.id)}
                                onToggleExpansion={toggleGroupExpansion}
                            />
                        ))}
                </AnimatePresence>
            </div>

            <div className="fixed bottom-6 right-6 flex flex-col gap-2">
                <div className="relative group">
                    <Button
                        variant="outline"
                        className="border-gray-300 text-gray-700 hover:bg-gray-100 hover:border-gray-400 px-4 py-1 text-sm font-medium transition-all duration-200 w-28"
                        onClick={handleAutoSelect}
                    >
                        Auto Select
                    </Button>
                    <div
                        className="absolute bottom-full right-0 mb-2 hidden group-hover:block bg-gray-700 text-white text-xs rounded py-1 px-3 shadow-md w-64 text-center"
                    >
                        Automatically keep the largest file and select others for deletion
                    </div>
                </div>
                <Button
                    variant="outline"
                    className="border-gray-300 text-gray-700 hover:bg-gray-100 hover:border-gray-400 px-4 py-1 text-sm font-medium transition-all duration-200 w-28"
                    onClick={handleConfirm}
                >
                    Confirm
                </Button>
            </div>
        </div>
    );
}