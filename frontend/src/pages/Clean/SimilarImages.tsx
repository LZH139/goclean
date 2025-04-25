import { useState, useEffect, useRef, useCallback } from "react";
import { AnimatePresence } from "framer-motion";
import { FileGroupCard } from "../../components/file/FileGroupCard.tsx";
import { FileGroup } from "@/types/file.ts";
import { Header } from "@/components/file/Header.tsx";

export default function SimilarImagePage() {
    const [deletedGroups, setDeletedGroups] = useState<Set<number>>(new Set());
    const [fileGroups, setFileGroups] = useState<FileGroup[]>([]);
    const [filesToShow, setFilesToShow] = useState<FileGroup[]>([]);
    const [currentPage, setCurrentPage] = useState(1);
    const [loading, setLoading] = useState(true);
    const [loadingMore, setLoadingMore] = useState(false);
    const [error, setError] = useState<string>("");
    const observerRef = useRef<HTMLDivElement>(null);
    const isFetchingRef = useRef(false); // 用于防止重复触发

    const PAGE_SIZE = 10;

    // Fetch similar images from the backend
    useEffect(() => {
        const fetchSimilarImages = async () => {
            try {
                setLoading(true);
                setError("");
                const response = await fetch("/api/similar-images", {
                    method: "GET",
                    headers: {
                        "Content-Type": "application/json",
                    },
                });

                if (!response.ok) {
                    throw new Error("Failed to fetch similar images");
                }

                const { data, error } = await response.json();
                if (error) {
                    throw new Error(error);
                }

                setFileGroups(data || []);
                setFilesToShow((data || []).slice(0, PAGE_SIZE));
                setCurrentPage(1);
            } catch (err) {
                setError(err instanceof Error ? err.message : "Error fetching similar images");
                console.error(err);
            } finally {
                setLoading(false);
            }
        };

        fetchSimilarImages();
    }, []);

    // 加载更多文件的函数，使用 useCallback 防止重复定义
    const loadMoreFiles = useCallback(() => {
        if (isFetchingRef.current || filesToShow.length >= fileGroups.length) {
            return; // 防止重复加载或没有更多数据
        }

        isFetchingRef.current = true; // 标记为正在加载
        setLoadingMore(true);

        const nextPage = currentPage + 1;
        const startIndex = currentPage * PAGE_SIZE;
        const endIndex = nextPage * PAGE_SIZE;
        const nextFiles = fileGroups.slice(startIndex, endIndex);

        // 模拟异步加载（可以替换为实际的异步操作）
        setTimeout(() => {
            setFilesToShow((prev) => [...prev, ...nextFiles]);
            setCurrentPage(nextPage);
            setLoadingMore(false);
            isFetchingRef.current = false; // 加载完成后重置标记
        }, 1); // 模拟网络延迟
    }, [fileGroups, filesToShow, currentPage]);

    // 设置 IntersectionObserver 监听页面底部
    useEffect(() => {
        if (!observerRef.current || loading || error || fileGroups.length === 0 || loadingMore) {
            return; // 避免在不必要时观察
        }

        const observer = new IntersectionObserver(
            (entries) => {
                if (entries[0].isIntersecting && !isFetchingRef.current) {
                    loadMoreFiles();
                }
            },
            {
                rootMargin: "200px", // 减小触发区域，防止过早触发
                threshold: 0,
            }
        );

        observer.observe(observerRef.current);

        return () => {
            if (observerRef.current) {
                observer.unobserve(observerRef.current);
            }
        };
    }, [loading, error, fileGroups, loadingMore, loadMoreFiles]);

    const handleDeleteGroup = (groupId: number) => {
        setDeletedGroups(new Set(deletedGroups).add(groupId));

        setTimeout(() => {
            const remainingGroups = fileGroups.filter((group) => group.id !== groupId);
            setFileGroups(remainingGroups);
            setFilesToShow(remainingGroups.slice(0, currentPage * PAGE_SIZE));
        }, 600);
    };

    const showContent = !loading && !error && fileGroups.length > 0;
    const showEmptyMessage = !loading && !error && fileGroups.length === 0;
    const hasMoreFiles = filesToShow.length < fileGroups.length;

    return (
        <div className="min-h-screen flex flex-col">
            <Header title={"Similar Images"} />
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
                        <p className="text-gray-500">No similar files found</p>
                    </div>
                )}

                {showContent && (
                    <div className="space-y-6 -mt-6">
                        <AnimatePresence>
                            {filesToShow
                                .filter((group: FileGroup) => !deletedGroups.has(group.id))
                                .map((group: FileGroup) => (
                                    <FileGroupCard
                                        key={group.id}
                                        group={group}
                                        onDeleteGroup={handleDeleteGroup}
                                        selectionAlgorithm={"size"}
                                    />
                                ))}
                        </AnimatePresence>
                    </div>
                )}

                {/* 加载更多提示 */}
                {showContent && hasMoreFiles && loadingMore && (
                    <div className="flex items-center justify-center py-4">
                        <p className="text-gray-500">Loading more...</p>
                    </div>
                )}

                {/* 哨兵元素 */}
                {showContent && hasMoreFiles && (
                    <div ref={observerRef} className="h-1 w-full"></div>
                )}
            </div>
        </div>
    );
}