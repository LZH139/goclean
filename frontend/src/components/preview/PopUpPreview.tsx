import {FileInfo} from "@/types/file.ts";
import {useState, useEffect, useRef} from "react";
import {AnimatePresence, motion} from "framer-motion";

interface FilePreviewModalProps {
    files: FileInfo[];
    index: number;
    onClose: () => void;
    onPrevious: () => void;
    onNext: () => void;
}

export function FilePreviewModal({
                                     files,
                                     index,
                                     onClose,
                                     onPrevious,
                                     onNext,
                                 }: FilePreviewModalProps) {
    const [previewContent, setPreviewContent] = useState<string | null>(null);
    const [previewType, setPreviewType] = useState<"image" | "text" | null>(null);
    const [clearPreviewContent, setClearPreviewContent] = useState<string | null>(null);
    const [error, setError] = useState<boolean>(false);
    const modalRef = useRef<HTMLDivElement>(null);

    const currentFile = files[index];

    useEffect(() => {
        const fetchPreview = async () => {
            setError(false);
            setPreviewContent(null);
            setPreviewType(null);

            if (!currentFile.preview) {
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
                setPreviewContent(null);
                setPreviewType(null);
            }
        };

        fetchPreview();

        return () => {
            if (previewContent) {
                URL.revokeObjectURL(previewContent);
            }
        };
    }, [currentFile.preview]);

    useEffect(() => {
        const fetchClearPreview = async () => {
            if (previewType === "image" && currentFile.preview) {
                try {
                    const response = await fetch(`/api/clear-preview/${currentFile.id}`);
                    if (!response.ok) throw new Error("Failed to fetch clear preview");

                    const data = await response.json();
                    if (!data?.content) {
                        throw new Error("Invalid clear preview content");
                    }

                    const base64Prefix = `data:${data.contentType};base64,`;
                    const clearImageSrc = base64Prefix + data.content;
                    setClearPreviewContent(clearImageSrc);
                } catch (err) {
                    console.error("Clear preview load failed:", err);
                    setClearPreviewContent(previewContent);
                }
            }
        };

        fetchClearPreview();
    }, [previewType, currentFile.preview, currentFile.id, previewContent]);

    useEffect(() => {
        document.body.style.overflow = "hidden";
        return () => {
            document.body.style.overflow = "";
        };
    }, []);

    const handlePrevious = (e: React.MouseEvent) => {
        e.stopPropagation();
        onPrevious();
    };

    const handleNext = (e: React.MouseEvent) => {
        e.stopPropagation();
        onNext();
    };

    const handleModalClose = (e: React.MouseEvent) => {
        e.stopPropagation();
        onClose();
    };

    if (!previewContent || !previewType || error) return null;

    return (
        <AnimatePresence>
            <motion.div
                className="fixed inset-0 bg-black/50 flex items-center justify-center z-50"
                initial={{opacity: 0}}
                animate={{opacity: 1}}
                exit={{opacity: 0}}
                transition={{duration: 0.2}}
                onClick={handleModalClose}
            >
                <motion.div
                    ref={modalRef}
                    className="bg-white rounded-lg max-w-3xl w-full max-h-[80vh] overflow-auto relative"
                    initial={{scale: 0.8, opacity: 0}}
                    animate={{scale: 1, opacity: 1}}
                    exit={{scale: 0.8, opacity: 0}}
                    transition={{duration: 0.2}}
                    onClick={(e) => e.stopPropagation()}
                >
                    <button
                        className="absolute top-2 right-2 p-1 bg-white/50 rounded-full hover:bg-white/70 transition-colors z-50"
                        style={{backdropFilter: "blur(8px)"}}
                        onClick={handleModalClose}
                    >
                        <svg className="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path
                                strokeLinecap="round"
                                strokeLinejoin="round"
                                strokeWidth={2}
                                d="M6 18L18 6M6 6l12 12"
                            />
                        </svg>
                    </button>

                    <button
                        className="absolute left-4 top-1/2 transform -translate-y-1/2 p-3 bg-white/30 rounded-full hover:bg-white/50 transition-colors z-50"
                        style={{backdropFilter: "blur(8px)"}}
                        onClick={handlePrevious}
                    >
                        <svg className="w-6 h-6 text-gray-800" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M15 19l-7-7 7-7"/>
                        </svg>
                    </button>
                    <button
                        className="absolute right-4 top-1/2 transform -translate-y-1/2 p-3 bg-white/30 rounded-full hover:bg-white/50 transition-colors z-50"
                        style={{backdropFilter: "blur(8px)"}}
                        onClick={handleNext}
                    >
                        <svg className="w-6 h-6 text-gray-800" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5l7 7-7 7"/>
                        </svg>
                    </button>

                    {previewType === "image" ? (
                        <img
                            src={clearPreviewContent || previewContent}
                            className="w-full h-auto max-h-[80vh] object-contain"
                            alt="enlarged preview"
                        />
                    ) : (
                        <div className="p-6">
                            <pre className="text-sm text-gray-600 whitespace-pre-wrap font-mono">
                                {previewContent}
                            </pre>
                        </div>
                    )}
                </motion.div>
            </motion.div>
        </AnimatePresence>
    );
}