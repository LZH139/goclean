import { useState, useEffect, useRef } from "react";
import { useLocation } from "react-router-dom";
import { FilePreview } from "../../components/file/FilePreview.tsx";
import { FileInfo } from "@/types/file.ts";
import { Header } from "../../components/file/Header";
import { Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button.tsx";
import { cn } from "@/lib/utils.ts";
import { motion, AnimatePresence } from "framer-motion";
import { FilePreviewModal } from "../../components/preview/FilePreviewModal.tsx";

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
    const loadingLockRef = useRef(false); // 使用 ref 防止竞态条件
    const [showModal, setShowModal] = useState<boolean>(false); // 控制模态窗口显示
    const [previewIndex, setPreviewIndex] = useState<number>(0); // 当前预览的文件索引

    const PAGE_SIZE = 50; // 每页显示的文件数量
    const LOAD_THRESHOLD = 0.5; // 当元素50%可见时开始加载更多内容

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

    // 设置 IntersectionObserver 监听页面滚动
    useEffect(() => {
        if (!observerRef.current || loading || error || files.length === 0) return;

        let observer: IntersectionObserver;

        // 创建一个防抖函数来处理滚动事件
        const handleIntersection = (entries: IntersectionObserverEntry[]) => {
            const hasMoreToLoad = filesToShow.length < files.length;
            const isNotCurrentlyLoading = !loadingMore && !loadingLockRef.current;

            if (entries[0].isIntersecting && hasMoreToLoad && isNotCurrentlyLoading) {
                loadMoreFiles();
            }
        };

        // 创建一个新的观察者，当哨兵元素进入视口时提前加载更多内容
        observer = new IntersectionObserver(handleIntersection, {
            rootMargin: "300px 0px", // 提前300px触发加载，这是关键优化点
            threshold: LOAD_THRESHOLD // 当哨兵元素50%可见时触发
        });

        observer.observe(observerRef.current);

        return () => {
            if (observerRef.current) {
                observer.unobserve(observerRef.current);
            }
        };
    }, [files, filesToShow, loading, loadingMore, error, currentPage]);

    // 加载更多文件的函数
    const loadMoreFiles = () => {
        // 使用 ref 进行锁定，防止并发调用
        if (loadingLockRef.current || filesToShow.length >= files.length) {
            return;
        }

        // 立即锁定，防止重复调用
        loadingLockRef.current = true;
        setLoadingMore(true);

        const nextPage = currentPage + 1;
        const startIndex = currentPage * PAGE_SIZE;
        const endIndex = nextPage * PAGE_SIZE;
        const nextFiles = files.slice(startIndex, endIndex);

        // 使用 requestAnimationFrame 确保在下一帧渲染前更新状态
        // 这比 setTimeout 更可靠，因为它与浏览器的渲染周期同步
        requestAnimationFrame(() => {
            setFilesToShow(prev => [...prev, ...nextFiles]);
            setCurrentPage(nextPage);

            // 使用微任务延迟解锁，确保状态已更新
            queueMicrotask(() => {
                setLoadingMore(false);
                loadingLockRef.current = false;
            });
        });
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

    // 打开预览模态窗口
    const openModal = (index: number) => {
        setPreviewIndex(index);
        setShowModal(true);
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
                                {filesToShow.map((file, index) => (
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
                                            onOpenModal={() => openModal(index)}
                                        />
                                    </motion.div>
                                ))}
                            </AnimatePresence>
                        </div>
                    </div>
                )}

                {/* 哨兵元素，位置提前，用于提前触发懒加载 */}
                {showContent && hasMoreFiles && (
                    <div
                        ref={observerRef}
                        className="h-20 w-full"
                    ></div>
                )}

                {/* 加载更多提示 */}
                {/*{showContent && (*/}
                {/*    <div className="w-full flex justify-center py-4">*/}
                {/*        {loadingMore && <p className="text-gray-500">Loading more...</p>}*/}
                {/*        {!loadingMore && !hasMoreFiles && files.length > 0 && (*/}
                {/*            <p className="text-gray-500"></p>*/}
                {/*        )}*/}
                {/*    </div>*/}
                {/*)}*/}
            </div>

            {/* 文件预览模态窗口 */}
            {showModal && (
                <FilePreviewModal
                    files={filesToShow}
                    initialIndex={previewIndex}
                    isOpen={showModal}
                    onClose={() => setShowModal(false)}
                />
            )}
        </div>
    );
}