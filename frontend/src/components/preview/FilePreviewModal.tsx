import { FileInfo } from "@/types/file.ts";
import { useState, useEffect, useRef, useMemo } from "react";
import { AnimatePresence, motion } from "framer-motion";

// 定义链表节点
interface LinkedListNode {
    file: FileInfo;
    next: LinkedListNode | null;
    prev: LinkedListNode | null;
}

// 预览内容类型
interface PreviewData {
    content: string | null;
    clearContent: string | null;
    type: "image" | "text" | null;
    error: boolean;
}

interface FilePreviewModalProps {
    files: FileInfo[];
    initialIndex?: number;
    isOpen?: boolean;
    onClose?: () => void;
}

export function FilePreviewModal({
                                     files,
                                     initialIndex = 0,
                                     isOpen: controlledIsOpen = false,
                                     onClose,
                                 }: FilePreviewModalProps) {
    const [isOpen, setIsOpen] = useState<boolean>(controlledIsOpen);
    const modalRef = useRef<HTMLDivElement>(null);
    const [currentNode, setCurrentNode] = useState<LinkedListNode | null>(null);
    const [previewCache, setPreviewCache] = useState<Map<string, PreviewData>>(new Map());

    // 创建环形链表
    const createCircularLinkedList = (files: FileInfo[], startIndex: number): LinkedListNode | null => {
        const validFiles = files.filter((file) => file?.preview);
        if (validFiles.length === 0) return null;

        const nodes: LinkedListNode[] = validFiles.map((file) => ({
            file,
            next: null,
            prev: null,
        }));

        for (let i = 0; i < nodes.length; i++) {
            nodes[i].next = nodes[(i + 1) % nodes.length];
            nodes[i].prev = nodes[(i - 1 + nodes.length) % nodes.length];
        }

        let currentIndex = 0;
        for (let i = 0; i < files.length; i++) {
            if (files[i]?.preview) {
                if (currentIndex === startIndex) {
                    return nodes[currentIndex];
                }
                currentIndex++;
            }
        }

        return nodes[0];
    };

    // 同步受控的 isOpen 状态并初始化链表
    useEffect(() => {
        setIsOpen(controlledIsOpen);
        if (controlledIsOpen) {
            const node = createCircularLinkedList(files, initialIndex);
            setCurrentNode(node);
        }
    }, [controlledIsOpen, initialIndex, files]);

    // 加载预览内容的函数
    const loadPreview = async (file: FileInfo): Promise<PreviewData> => {
        if (!file?.preview) {
            return { content: null, clearContent: null, type: null, error: true };
        }

        // 检查缓存
        const cached = previewCache.get(file.preview);
        if (cached) {
            return cached;
        }

        try {
            // 并行加载预览和清晰图片
            const [previewResponse, clearResponse] = await Promise.all([
                fetch(`/api/preview/${file.preview}`),
                file.preview.endsWith(".jpg") ? fetch(`/api/clear-preview/${file.id}`) : null,
            ]);

            if (!previewResponse.ok) throw new Error("Failed to fetch preview");
            const previewData = await previewResponse.json();
            if (!previewData?.content) throw new Error("Invalid preview content");

            let content: string | null = null;
            let clearContent: string | null = null;
            let type: "image" | "text" | null = null;

            if (file.preview.endsWith(".jpg")) {
                const base64Prefix = `data:${previewData.contentType};base64,`;
                content = base64Prefix + previewData.content;
                type = "image";

                if (clearResponse && clearResponse.ok) {
                    const clearData = await clearResponse.json();
                    clearContent = `data:${clearData.contentType};base64,${clearData.content}`;
                } else {
                    clearContent = content;
                }
            } else if (file.preview.endsWith(".txt")) {
                content = previewData.content.slice(0, 500);
                type = "text";
            } else {
                throw new Error("Unsupported preview type");
            }

            const previewDataResult: PreviewData = { content, clearContent, type, error: false };
            setPreviewCache((prev) => new Map(prev).set(file.preview, previewDataResult));
            return previewDataResult;
        } catch (err) {
            console.error("Preview load failed:", err);
            const errorData: PreviewData = { content: null, clearContent: null, type: null, error: true };
            setPreviewCache((prev) => new Map(prev).set(file.preview, errorData));
            return errorData;
        }
    };

    // 预加载当前、上一个和下一个文件的预览
    useEffect(() => {
        if (isOpen && currentNode) {
            const filesToLoad = [
                currentNode.file,
                currentNode.prev?.file,
                currentNode.next?.file,
            ].filter(Boolean) as FileInfo[];

            filesToLoad.forEach((file) => {
                if (!previewCache.has(file.preview)) {
                    loadPreview(file);
                }
            });
        }
    }, [currentNode, isOpen]);

    // 控制页面滚动
    useEffect(() => {
        if (isOpen) {
            document.body.style.overflow = "hidden";
        }
        return () => {
            document.body.style.overflow = "";
        };
    }, [isOpen]);

    // 切换到上一个文件
    const handlePrevious = (e: React.MouseEvent) => {
        e.stopPropagation();
        if (currentNode?.prev) {
            setCurrentNode(currentNode.prev);
        }
    };

    // 切换到下一个文件
    const handleNext = (e: React.MouseEvent) => {
        e.stopPropagation();
        if (currentNode?.next) {
            setCurrentNode(currentNode.next);
        }
    };

    // 关闭模态框
    const handleModalClose = (e: React.MouseEvent) => {
        e.stopPropagation();
        setIsOpen(false);
        if (onClose) {
            onClose();
        }
    };

    // 获取当前文件的预览数据
    const currentPreview = useMemo(() => {
        if (!currentNode) return { content: null, clearContent: null, type: null, error: false };
        return previewCache.get(currentNode.file.preview) || { content: null, clearContent: null, type: null, error: false };
    }, [currentNode, previewCache]);

    // 如果模态框未打开、没有当前节点或有错误，则不渲染
    if (!isOpen || !currentNode || currentPreview.error) return null;

    return (
        <AnimatePresence>
            <motion.div
                className="fixed inset-0 bg-black/50 flex items-center justify-center z-50"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                onClick={handleModalClose}
            >
                <motion.div
                    ref={modalRef}
                    className="bg-white rounded-lg max-w-3xl w-full max-h-[80vh] overflow-auto relative"
                    initial={{ scale: 0.8, opacity: 0 }}
                    animate={{ scale: 1, opacity: 1 }}
                    exit={{ scale: 0.8, opacity: 0 }}
                    onClick={(e) => e.stopPropagation()}
                >
                    <button
                        className="absolute top-2 right-2 p-1 bg-white/50 rounded-full hover:bg-white/70 transition-colors z-50"
                        style={{ backdropFilter: "blur(8px)" }}
                        onClick={handleModalClose}
                    >
                        <svg className="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M6 18L18 6M6 6l12 12" />
                        </svg>
                    </button>

                    {files.filter((file) => file?.preview).length > 1 && (
                        <>
                            <button
                                className="absolute left-4 top-1/2 -translate-y-1/2 p-3 bg-white/30 rounded-full hover:bg-white/50 z-50"
                                style={{ backdropFilter: "blur(8px)" }}
                                onClick={handlePrevious}
                            >
                                <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M15 19l-7-7 7-7" />
                                </svg>
                            </button>
                            <button
                                className="absolute right-4 top-1/2 -translate-y-1/2 p-3 bg-white/30 rounded-full hover:bg-white/50 z-50"
                                style={{ backdropFilter: "blur(8px)" }}
                                onClick={handleNext}
                            >
                                <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5l7 7-7 7" />
                                </svg>
                            </button>
                        </>
                    )}

                    {currentPreview.type === "image" && currentPreview.content ? (
                        <motion.img
                            key={currentNode.file.preview}
                            src={currentPreview.clearContent || currentPreview.content}
                            className="w-full h-auto max-h-[80vh] object-contain"
                            alt="预览"
                            initial={{ opacity: 0 }}
                            animate={{ opacity: 1 }}
                            transition={{ duration: 0.2 }}
                        />
                    ) : currentPreview.type === "text" && currentPreview.content ? (
                        <div className="p-6">
                            <pre className="text-sm text-gray-600 whitespace-pre-wrap font-mono">{currentPreview.content}</pre>
                        </div>
                    ) : (
                        <div className="p-6 text-center text-gray-600">Loading...</div>
                    )}
                </motion.div>
            </motion.div>
        </AnimatePresence>
    );
}