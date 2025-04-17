import {useState} from "react";
import {Button} from "@/components/ui/button";
import {AnimatePresence} from "framer-motion";
import {useNavigate, useLocation} from "react-router-dom";
import {ArrowLeft} from "lucide-react";
import {FileGroupCard} from "../../components/file/FileGroupCard.tsx";
import {fakeFileGroups} from "../untils/fakeDatas.ts";
import {FileGroup} from "@/types/file.ts";


export default function FilesPage() {
    const [selectedFiles, setSelectedFiles] = useState<Set<number>>(new Set());
    const [deletedGroups, setDeletedGroups] = useState<Set<number>>(new Set());
    const [expandedGroups, setExpandedGroups] = useState<Set<number>>(new Set());
    const navigate = useNavigate();

    // 使用 useLocation 从路由的 state 中获取数据
    const location = useLocation();
    const {extension} = location.state || {};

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

    const handleConfirm = () => {
        console.log("Confirmed selections:", Array.from(selectedFiles));
    };

    // 如果从饼图传递了文件扩展名，则过滤文件组
    const filteredGroups = extension
        ? fakeFileGroups.filter((group: FileGroup) => {
            return group.FileInfos.some(file =>
                file.path.toLowerCase().endsWith(`.${extension.toLowerCase()}`));
        })
        : fakeFileGroups;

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

            <h1 className="text-3xl font-bold mb-6 text-center">
                {extension ? `${extension.toUpperCase()} Files` : "Similar Files"}
            </h1>

            <div className="space-y-6">
                <AnimatePresence>
                    {filteredGroups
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