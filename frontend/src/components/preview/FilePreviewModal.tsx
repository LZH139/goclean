import { FileInfo } from "@/types/file.ts";
import { useState, useEffect, useRef, useMemo } from "react";
import { AnimatePresence, motion } from "framer-motion";

interface LinkedListNode {
    file: FileInfo;
    next: LinkedListNode | null;
    prev: LinkedListNode | null;
}

interface PreviewData {
    content: string | null;
    clearContent: string | null;
    type: "image" | "text" | null;
    error: boolean;
    width?: number;
    height?: number;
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

    useEffect(() => {
        setIsOpen(controlledIsOpen);
        if (controlledIsOpen) {
            const node = createCircularLinkedList(files, initialIndex);
            setCurrentNode(node);
        }
    }, [controlledIsOpen, initialIndex, files]);

    const loadPreview = async (file: FileInfo): Promise<PreviewData> => {
        if (!file?.preview) {
            return { content: null, clearContent: null, type: null, error: true };
        }

        const cached = previewCache.get(file.preview);
        if (cached) {
            return cached;
        }

        try {
            const [previewResponse, clearResponse] = await Promise.all([
                fetch(`/api/preview/${file.preview}`),
                file.preview.endsWith(".jpg") ? fetch(`/api/clear-preview/${file.id}`) : null,
            ]);

            if (!previewResponse.ok) throw new Error("Failed to fetch preview");
            const previewData = await previewResponse.json();

            if (previewData.content === undefined) throw new Error("Invalid preview content");

            let content: string | null = null;
            let clearContent: string | null = null;
            let type: "image" | "text" | null = null;
            let width: number | undefined;
            let height: number | undefined;

            if (file.preview.endsWith(".jpg")) {
                const base64Prefix = `data:${previewData.contentType};base64,`;
                content = previewData.content ? base64Prefix + previewData.content : null;
                type = "image";

                if (!content) throw new Error("Empty image content");

                if (previewData.width && previewData.height) {
                    width = previewData.width;
                    height = previewData.height;
                } else {
                    const img = new Image();
                    img.src = content;
                    await new Promise((resolve) => {
                        img.onload = resolve;
                    });
                    width = img.width;
                    height = img.height;
                }

                if (clearResponse && clearResponse.ok) {
                    const clearData = await clearResponse.json();
                    clearContent = `data:${clearData.contentType};base64,${clearData.content}`;
                } else {
                    clearContent = content;
                }
            } else if (file.preview.endsWith(".txt")) {
                content = previewData.content?.slice(0, 500) || '';
                type = "text";
                width = 1080;
                height = 1080;
            } else {
                throw new Error("Unsupported preview type");
            }

            const previewDataResult: PreviewData = {
                content,
                clearContent,
                type,
                error: false,
                width,
                height
            };
            setPreviewCache((prev) => new Map(prev).set(file.preview, previewDataResult));
            return previewDataResult;
        } catch (err) {
            console.error("Preview load failed:", err);
            const errorData: PreviewData = { content: null, clearContent: null, type: null, error: true };
            setPreviewCache((prev) => new Map(prev).set(file.preview, errorData));
            return errorData;
        }
    };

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

    useEffect(() => {
        if (isOpen) {
            document.body.style.overflow = "hidden";
        }
        return () => {
            document.body.style.overflow = "";
        };
    }, [isOpen]);

    const handlePrevious = (e: React.MouseEvent) => {
        e.stopPropagation();
        if (currentNode?.prev) {
            setCurrentNode(currentNode.prev);
        }
    };

    const handleNext = (e: React.MouseEvent) => {
        e.stopPropagation();
        if (currentNode?.next) {
            setCurrentNode(currentNode.next);
        }
    };

    const handleModalClose = (e: React.MouseEvent) => {
        e.stopPropagation();
        setIsOpen(false);
        onClose?.();
    };

    const currentPreview = useMemo(() => {
        if (!currentNode) return { content: null, clearContent: null, type: null, error: false };
        return previewCache.get(currentNode.file.preview) || { content: null, clearContent: null, type: null, error: false };
    }, [currentNode, previewCache]);

    const modalStyle = useMemo(() => {
        if (!currentPreview.width || !currentPreview.height) {
            return {};
        }

        let width: number;
        let height: number;

        if (currentPreview.type === "text") {
            width = 1080;
            height = 1080;
        } else if (currentPreview.width === 1080) {
            width = 1080;
            height = currentPreview.height;
        } else if (currentPreview.height === 1080) {
            width = currentPreview.width;
            height = 1080;
        } else {
            const ratio = currentPreview.width / currentPreview.height;
            if (ratio > 1) {
                width = 1080;
                height = Math.floor(1080 / ratio);
            } else {
                height = 1080;
                width = Math.floor(1080 * ratio);
            }
        }

        const maxWidth = Math.floor(window.innerWidth * 0.9);
        const maxHeight = Math.floor(window.innerHeight * 0.9);

        if (width > maxWidth) {
            const ratio = width / height;
            width = maxWidth;
            height = Math.floor(width / ratio);
        }

        if (height > maxHeight) {
            const ratio = width / height;
            height = maxHeight;
            width = Math.floor(height * ratio);
        }

        return {
            width: `${width}px`,
            height: `${height}px`,
            padding: 0,
            margin: 0,
            overflow: 'hidden'
        };
    }, [currentPreview]);

    const imageContainerStyle = useMemo(() => ({
        width: '100%',
        height: '100%',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: 0,
        margin: 0,
        overflow: 'hidden',
        backgroundColor: currentPreview.type === 'text' ? '#fff' : 'transparent'
    }), [currentPreview.type]);

    const getNavButtonStyle = (direction: 'left' | 'right') => ({
        position: 'fixed',
        top: '50%',
        transform: 'translateY(-50%)',
        [direction]: '10%',
        backgroundColor: 'rgba(255, 255, 255, 0.3)',
        borderRadius: '9999px',
        padding: '12px',
        zIndex: 50,
        backdropFilter: 'blur(8px)',
        transition: 'background-color 0.2s',
    } as React.CSSProperties);

    if (!isOpen || !currentNode || currentPreview.error) return null;

    return (
        <AnimatePresence>
            <motion.div
                className="fixed inset-0 bg-black/80 flex items-center justify-center z-50"
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                onClick={handleModalClose}
            >
                {files.filter((file) => file?.preview).length > 1 && (
                    <>
                        <button
                            style={getNavButtonStyle('left')}
                            onClick={handlePrevious}
                            onMouseEnter={(e) => e.currentTarget.style.backgroundColor = 'rgba(255, 255, 255, 0.5)'}
                            onMouseLeave={(e) => e.currentTarget.style.backgroundColor = 'rgba(255, 255, 255, 0.3)'}
                        >
                            <svg className="w-6 h-6" fill="none" stroke="#000000" viewBox="0 0 24 24">
                                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M15 19l-7-7 7-7" />
                            </svg>
                        </button>
                        <button
                            style={getNavButtonStyle('right')}
                            onClick={handleNext}
                            onMouseEnter={(e) => e.currentTarget.style.backgroundColor = 'rgba(255, 255, 255, 0.5)'}
                            onMouseLeave={(e) => e.currentTarget.style.backgroundColor = 'rgba(255, 255, 255, 0.3)'}
                        >
                            <svg className="w-6 h-6" fill="none" stroke="#000000" viewBox="0 0 24 24">
                                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5l7 7-7 7" />
                            </svg>
                        </button>
                    </>
                )}

                <motion.div
                    ref={modalRef}
                    className="rounded-lg overflow-hidden relative"
                    style={{...modalStyle, backgroundColor: currentPreview.type === 'text' ? '#fff' : 'transparent'}}
                    initial={{scale: 0.8, opacity: 0}}
                    animate={{scale: 1, opacity: 1}}
                    exit={{scale: 0.8, opacity: 0}}
                    onClick={(e) => e.stopPropagation()}
                >
                    <div style={imageContainerStyle}>
                        {currentPreview.type === "image" && currentPreview.content ? (
                            <motion.img
                                key={currentNode.file.preview}
                                src={currentPreview.clearContent || currentPreview.content}
                                style={{
                                    width: '100%',
                                    height: '100%',
                                    objectFit: 'contain',
                                    display: 'block',
                                }}
                                alt="预览"
                                initial={{ opacity: 0 }}
                                animate={{ opacity: 1 }}
                                transition={{ duration: 0.2 }}
                            />
                        ) : currentPreview.type === "text" ? (
                            <div className="p-6 w-full h-full overflow-auto bg-white">
                                <pre className="text-sm text-gray-600 whitespace-pre-wrap font-mono">
                                    {currentPreview.content}
                                </pre>
                            </div>
                        ) : (
                            <div className="p-6 text-center text-gray-600 flex items-center justify-center h-full">
                                Loading...
                            </div>
                        )}
                    </div>
                </motion.div>
            </motion.div>
        </AnimatePresence>
    );
}