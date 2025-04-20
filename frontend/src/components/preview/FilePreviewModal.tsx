import { FileInfo } from "@/types/file.ts";
import { useState, useEffect, useRef } from "react";
import { AnimatePresence, motion } from "framer-motion";

interface FilePreviewModalProps {
    files: FileInfo[];
    initialIndex?: number;
    isOpen?: boolean;
    onClose?: () => void; // 新增回调，用于通知父组件关闭
}

export function FilePreviewModal({
                                     files,
                                     initialIndex = 0,
                                     isOpen: controlledIsOpen = false,
                                     onClose,
                                 }: FilePreviewModalProps) {
    const [previewContent, setPreviewContent] = useState<string | null>(null);
    const [previewType, setPreviewType] = useState<"image" | "text" | null>(null);
    const [clearPreviewContent, setClearPreviewContent] = useState<string | null>(null);
    const [error, setError] = useState<boolean>(false);
    const [currentIndex, setCurrentIndex] = useState<number>(initialIndex);
    const modalRef = useRef<HTMLDivElement>(null);

    // 同步受控的 isOpen 状态
    const [isOpen, setIsOpen] = useState<boolean>(controlledIsOpen);

    // 监听父组件传入的 isOpen 和 initialIndex 变化
    useEffect(() => {
        setIsOpen(controlledIsOpen);
        if (controlledIsOpen) {
            // 每次打开模态框时重置 error 和 currentIndex
            setError(false);
            if (files.length > 0 && initialIndex >= 0 && initialIndex < files.length) {
                setCurrentIndex(initialIndex);
            } else {
                setError(true);
            }
        }
    }, [controlledIsOpen, initialIndex, files]);

    const currentFile = files[currentIndex];

    // 加载预览内容
    useEffect(() => {
        const fetchPreview = async () => {
            setError(false);
            setPreviewContent(null);
            setPreviewType(null);

            if (!currentFile?.preview) {
                setError(true);
                return;
            }

            try {
                const response = await fetch(`/api/preview/${currentFile.preview}`);
                if (!response.ok) throw new Error("Failed to fetch preview");
                const data = await response.json();

                if (!data?.content) {
                    throw new Error("Invalid preview content");
                }

                if (currentFile.preview.endsWith(".jpg")) {
                    const base64Prefix = `data:${data.contentType};base64,`;
                    const imageSrc = base64Prefix + data.content;
                    setPreviewContent(imageSrc);
                    setPreviewType("image");
                } else if (currentFile.preview.endsWith(".txt")) {
                    setPreviewContent(data.content.slice(0, 500));
                    setPreviewType("text");
                } else {
                    throw new Error("Unsupported preview type");
                }
            } catch (err) {
                console.error("Preview load failed:", err);
                setError(true);
            }
        };

        if (isOpen && currentFile) {
            fetchPreview();
        }

        return () => {
            if (previewContent) {
                URL.revokeObjectURL(previewContent);
            }
        };
    }, [currentFile?.preview, isOpen]);

    // 加载清晰预览（仅对图片）
    useEffect(() => {
        const fetchClearPreview = async () => {
            if (previewType === "image" && currentFile?.preview) {
                try {
                    const response = await fetch(`/api/clear-preview/${currentFile.id}`);
                    if (!response.ok) throw new Error("Failed to fetch clear preview");
                    const data = await response.json();

                    const base64Prefix = `data:${data.contentType};base64,`;
                    const clearImageSrc = base64Prefix + data.content;
                    setClearPreviewContent(clearImageSrc);
                } catch (err) {
                    setClearPreviewContent(previewContent);
                }
            }
        };

        if (isOpen && previewType === "image") {
            fetchClearPreview();
        }
    }, [previewType, currentFile?.preview, currentFile?.id, previewContent, isOpen]);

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
        let prevIndex = currentIndex;
        const len = files.length;
        let stepsChecked = 0;

        do {
            prevIndex = (prevIndex - 1 + len) % len;
            stepsChecked++;
        } while (stepsChecked <= len && !files[prevIndex]?.preview);

        if (stepsChecked <= len) {
            setCurrentIndex(prevIndex);
            setError(false); // 重置错误状态
        } else {
            setError(true);
        }
    };

    // 切换到下一个文件
    const handleNext = (e: React.MouseEvent) => {
        e.stopPropagation();
        let nextIndex = currentIndex;
        const len = files.length;
        let stepsChecked = 0;

        do {
            nextIndex = (nextIndex + 1) % len;
            stepsChecked++;
        } while (stepsChecked <= len && !files[nextIndex]?.preview);

        if (stepsChecked <= len) {
            setCurrentIndex(nextIndex);
            setError(false); // 重置错误状态
        } else {
            setError(true);
        }
    };

    // 关闭模态框
    const handleModalClose = (e: React.MouseEvent) => {
        e.stopPropagation();
        setIsOpen(false);
        setError(false); // 重置错误状态
        if (onClose) {
            onClose(); // 通知父组件关闭
        }
    };

    // 如果模态框未打开、文件列表为空或有错误，则不渲染
    if (!isOpen || files.length === 0 || error) return null;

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

                    {files.length > 1 && (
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

                    {previewType === "image" ? (
                        <img
                            src={clearPreviewContent || previewContent || ""}
                            className="w-full h-auto max-h-[80vh] object-contain"
                            alt="预览"
                        />
                    ) : (
                        <div className="p-6">
                            <pre className="text-sm text-gray-600 whitespace-pre-wrap font-mono">{previewContent}</pre>
                        </div>
                    )}
                </motion.div>
            </motion.div>
        </AnimatePresence>
    );
}