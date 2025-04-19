import {useState, useEffect} from "react";
import {useLocation} from "react-router-dom";
import {FilePreview} from "../../components/file/FilePreview.tsx";
import {FileInfo} from "@/types/file.ts";
import {Header} from "../../components/file/Header"; // 导入刚创建的Header组件

export default function FilesPage() {
    const [selectedFiles, setSelectedFiles] = useState<Set<number>>(new Set());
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

    const toggleFileSelection = (fileId: number) => {
        const newSelected = new Set(selectedFiles);
        if (newSelected.has(fileId)) {
            newSelected.delete(fileId);
        } else {
            newSelected.add(fileId);
        }
        setSelectedFiles(newSelected);
    };

    const showContent = !loading && !error && files.length > 0;
    const showEmptyMessage = !loading && !error && files.length === 0;

    // 动态计算标题
    const pageTitle = extension ? `${extension.toUpperCase()} Files` : "Files";

    return (
        <div className="min-h-screen flex flex-col">
            {/* Header */}
            <Header title={pageTitle}/>

            {/* 内容区域 */}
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
                            {files.map((file) => (
                                <div key={file.id} className="w-full aspect-square">
                                    <FilePreview
                                        file={file}
                                        isSelected={selectedFiles.has(file.id)}
                                        onToggleSelection={() => toggleFileSelection(file.id)}
                                    />
                                </div>
                            ))}
                        </div>
                    </div>
                )}
            </div>
        </div>
    );
}