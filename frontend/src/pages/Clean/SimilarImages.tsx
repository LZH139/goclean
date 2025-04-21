import { useState, useEffect, useRef } from "react";
import { AnimatePresence } from "framer-motion";
import { FileGroupCard } from "../../components/file/FileGroupCard.tsx";
import { FileGroup } from "@/types/file.ts";
import { Header } from "@/components/file/Header.tsx";

export default function SimilarImagePage() {
    const [deletedGroups, setDeletedGroups] = useState<Set<number>>(new Set());
    const [fileGroups, setFileGroups] = useState<FileGroup[]>([]); // 存储所有文件组
    const [filesToShow, setFilesToShow] = useState<FileGroup[]>([]); // 存储当前渲染的文件组
    const [currentPage, setCurrentPage] = useState(1); // 当前页码
    const [loading, setLoading] = useState(true); // 初始加载状态
    const [loadingMore, setLoadingMore] = useState(false); // 加载更多时的状态
    const [error, setError] = useState<string>(""); // 错误信息
    const observerRef = useRef<HTMLDivElement>(null); // 用于 IntersectionObserver 的哨兵元素

    const PAGE_SIZE = 10; // 每页显示的文件组数量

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
                // 初始显示第一页数据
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

    // 设置 IntersectionObserver 监听页面底部，提前触发加载
    useEffect(() => {
        if (!observerRef.current || loading || error || fileGroups.length === 0) return;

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
    }, [fileGroups, loading, loadingMore, error]);

    // 加载更多文件的函数
    const loadMoreFiles = () => {
        if (filesToShow.length >= fileGroups.length) {
            // 没有更多数据
            return;
        }

        setLoadingMore(true);
        const nextPage = currentPage + 1;
        const startIndex = currentPage * PAGE_SIZE;
        const endIndex = nextPage * PAGE_SIZE;
        const nextFiles = fileGroups.slice(startIndex, endIndex);

        // 直接追加下一页数据
        setFilesToShow((prev) => [...prev, ...nextFiles]);
        setCurrentPage(nextPage);
        setLoadingMore(false);
    };

    const handleDeleteGroup = (groupId: number) => {
        // 只更新删除组的集合，不立即更新 fileGroups
        setDeletedGroups(new Set(deletedGroups).add(groupId));

        // 延迟更新 fileGroups，给动画足够时间完成
        setTimeout(() => {
            const remainingGroups = fileGroups.filter((group) => group.id !== groupId);
            setFileGroups(remainingGroups);
            setFilesToShow(remainingGroups.slice(0, currentPage * PAGE_SIZE));
        }, 600); // 确保动画有足够时间完成
    };

    const showContent = !loading && !error && fileGroups.length > 0;
    const showEmptyMessage = !loading && !error && fileGroups.length === 0;
    const hasMoreFiles = filesToShow.length < fileGroups.length;

    return (
        <div className="min-h-screen flex flex-col">
            {/* Header */}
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

                {/* 哨兵元素，用于触发懒加载 */}
                {showContent && hasMoreFiles && (
                    <div ref={observerRef} className="h-1 w-full"></div>
                )}
            </div>
        </div>
    );
}