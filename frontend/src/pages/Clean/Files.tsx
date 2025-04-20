import { useState, useEffect, useRef } from "react";
import { useLocation } from "react-router-dom";
import { FilePreview } from "../../components/file/FilePreview.tsx";
import { FileInfo } from "@/types/file.ts";
import { Header } from "../../components/file/Header";
import { Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button.tsx";
import { cn } from "@/lib/utils.ts";
import { motion, AnimatePresence } from "framer-motion";

export default function FilesPage() {
    const [selectedFiles, setSelectedFiles] = useState<Set<string>>(new Set());
    const [files, setFiles] = useState<FileInfo[]>([]); // 存储所有文件
    const [filesToShow, setFilesToShow] = useState<FileInfo[]>([]); // 存储当前渲染的文件
    const [currentPage, setCurrentPage] = useState(1); // 当前页码
    const [loading, setLoading] = useState(true); // 初始加载状态
    const [loadingMore, setLoadingMore] = useState(false); // 加载更多时的状态
    const [error, setError] = useState<string>(""); // 错误信息
    const [feedback] = useState<{ type: "success" | "error"; message: string } | null>(null);
    const location = useLocation();
    const { extension } = location.state || {};
    const observerRef = useRef<HTMLDivElement>(null); // 用于 IntersectionObserver 的哨兵元素

    const PAGE_SIZE = 20; // 每页显示的文件数量

    // 初始加载文件数据
    useEffect(() => {
        const fetchFiles = async () => {
            if (!extension) {
                setFiles([]);
                setFilesToShow([]);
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
                    body: JSON.stringify({ fileType: extension }),
                });

                if (!response.ok) {
                    throw new Error("Failed to fetch files");
                }

                const { data, error } = await response.json();
                if (error) {
                    throw new Error(error);
                }

                setFiles(data || []);
                // 初始显示第一页数据
                setFilesToShow((data || []).slice(0, PAGE_SIZE));
                setCurrentPage(1);
            } catch (err) {
                setError(err instanceof Error ? err.message : "Error fetching files");
                console.error(err);
            } finally {
                setLoading(false);
            }
        };

        fetchFiles();
    }, [extension]);

    // 设置 IntersectionObserver 监听页面底部，提前触发加载
    useEffect(() => {
        if (!observerRef.current || loading || error || files.length === 0) return;

        const observer = new IntersectionObserver(
            (entries) => {
                if (entries[0].isIntersecting && !loadingMore) {
                    // 用户滚动到距离底部 500px 时，加载下一页
                    loadMoreFiles();
                }
            },
            {
                rootMargin: "500px", // 提前 500px 触发加载
                threshold: 0, // 哨兵元素刚进入扩展区域时触发
            }
        );

        observer.observe(observerRef.current);

        return () => {
            if (observerRef.current) {
                observer.unobserve(observerRef.current);
            }
        };
    }, [files, loading, loadingMore, error]);

    // 加载更多文件的函数
    const loadMoreFiles = () => {
        if (filesToShow.length >= files.length) {
            // 没有更多数据
            return;
        }

        setLoadingMore(true);
        const nextPage = currentPage + 1;
        const startIndex = currentPage * PAGE_SIZE;
        const endIndex = nextPage * PAGE_SIZE;
        const nextFiles = files.slice(startIndex, endIndex);

        // 直接追加下一页数据，无需模拟延迟
        setFilesToShow((prev) => [...prev, ...nextFiles]);
        setCurrentPage(nextPage);
        setLoadingMore(false);
    };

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

            // 过滤掉已删除的文件
            const remainingFiles = files.filter((file) => !selectedFiles.has(file.id));
            setFiles(remainingFiles);
            setFilesToShow(remainingFiles.slice(0, currentPage * PAGE_SIZE));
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
    const hasMoreFiles = filesToShow.length < files.length;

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
                        <Trash2 className="h-4 w-4 text-red-600" />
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
                        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 justify-items-center">
                            <AnimatePresence>
                                {filesToShow.map((file) => (
                                    <motion.div
                                        key={file.id}
                                        className="w-full aspect-square"
                                        initial={{ scale: 1, opacity: 1 }}
                                        animate={{ scale: 1, opacity: 1 }}
                                        exit={{
                                            scale: 0,
                                            opacity: 0,
                                            transition: { duration: 0.2, ease: "easeInOut" },
                                        }}
                                        layout
                                        transition={{ layout: { duration: 0.3, ease: "easeInOut" } }}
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

                {/* 哨兵元素，用于触发懒加载 */}
                {showContent && hasMoreFiles && (
                    <div ref={observerRef} className="h-1 w-full"></div>
                )}
            </div>
        </div>
    );
}