import {File, Video} from "lucide-react";
import {formatFileSize} from "@/pages/untils/utils.tsx";
import {FileInfo} from "@/types/file.ts";
import {useState, useEffect, useRef} from "react";

interface FilePreviewProps {
    file: FileInfo;
    isSelected: boolean;
    onToggleSelection: () => void;
}

export function FilePreview({
                                file,
                                isSelected,
                                onToggleSelection,
                            }: FilePreviewProps) {
    const [previewContent, setPreviewContent] = useState<string | null>(null);
    const [previewType, setPreviewType] = useState<"image" | "text" | null>(null);
    const [error, setError] = useState<boolean>(false);
    const [showModal, setShowModal] = useState<boolean>(false);
    const modalRef = useRef<HTMLDivElement>(null);

    useEffect(() => {
        const fetchPreview = async () => {
            // 重置状态
            setError(false);
            setPreviewContent(null);
            setPreviewType(null);

            if (!file.preview) {
                setError(true);
                return;
            }

            try {
                const response = await fetch(`/api/preview/${file.preview}`);
                if (!response.ok) throw new Error("Failed to fetch preview");

                const data = await response.json();

                // 增加数据有效性校验
                if (!data?.content) {
                    throw new Error("Invalid preview content");
                }

                if (file.preview.endsWith(".jpg")) {
                    const base64Prefix = `data:${data.contentType};base64,`;
                    const imageSrc = base64Prefix + data.content;
                    setPreviewContent(imageSrc);
                    setPreviewType("image");
                } else if (file.preview.endsWith(".txt")) {
                    setPreviewContent(data.content.slice(0, 500)); // 限制预览文本长度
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
            // 只在组件卸载或file.preview变化时释放资源
            if (previewContent) {
                URL.revokeObjectURL(previewContent);
            }
        };
    }, [file.preview]); // 关键修改：移除previewType依赖

    useEffect(() => {
        if (showModal) {
            document.body.style.overflow = "hidden";
        } else {
            document.body.style.overflow = "";
        }
        return () => {
            document.body.style.overflow = "";
        };
    }, [showModal]);

    const handleModalClose = (e: React.MouseEvent) => {
        e.stopPropagation();
        setShowModal(false);
    };

    const renderPreview = () => {
        if (error || !file.preview || !previewContent || !previewType) {
            const Icon = file.type.includes("mp4") ? Video : File;
            return (
                <div className="relative w-full h-full flex flex-col items-center justify-center bg-gray-100">
                    {/* 选中状态白色遮罩 */}
                    {isSelected && (
                        <div className="absolute inset-0 bg-white/50 backdrop-blur-[1px] z-25"/>
                    )}
                    <Icon className="w-12 h-12 text-gray-400 relative z-20"/>
                    <span className="text-sm font-medium text-gray-400 tracking-tight relative z-20">{file.type}</span>
                    {isSelected && (
                        <div className="absolute top-2 right-2 p-1 bg-white/50 rounded-full z-30"
                             style={{backdropFilter: "blur(8px)"}}>
                            <svg className="w-4 h-4 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7"/>
                            </svg>
                        </div>
                    )}
                </div>
            );
        }

        return (
            <div className="relative w-full h-full">
                {/* 选中状态白色遮罩 */}
                {isSelected && (
                    <div className="absolute inset-0 bg-white/50 backdrop-blur-[1px] z-25"/>
                )}
                {previewType === "image" ? (
                    <img
                        src={previewContent}
                        className="w-full h-full object-cover relative z-20"
                        alt="preview"
                    />
                ) : (
                    <div className="w-full h-full flex items-center justify-center bg-gray-100 relative z-20">
                        <pre className="text-xs text-gray-600 whitespace-pre-wrap overflow-auto max-h-full font-mono">
                            {previewContent}
                        </pre>
                    </div>
                )}
                <button
                    className="absolute top-2 right-2 p-1 bg-white/50 rounded-full hover:bg-white/70 transition-colors z-30"
                    style={{backdropFilter: "blur(8px)"}}
                    onClick={(e) => {
                        if (!isSelected) {
                            e.stopPropagation();
                            setShowModal(true);
                        }
                    }}
                >
                    {isSelected ? (
                        <svg className="w-4 h-4 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7"/>
                        </svg>
                    ) : (
                        <svg className="w-4 h-4 text-gray-600" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2}
                                  d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"/>
                        </svg>
                    )}
                </button>
            </div>
        );
    };

    const renderModal = () => {
        if (!showModal || !previewContent || !previewType) return null;

        return (
            <div className="fixed inset-0 bg-black/50 flex items-center justify-center z-50" onClick={handleModalClose}>
                <div
                    ref={modalRef}
                    className="bg-white rounded-lg max-w-3xl w-full max-h-[80vh] overflow-auto relative"
                    onClick={(e) => e.stopPropagation()}
                >
                    <button
                        className="absolute top-2 right-2 p-1 bg-white/50 rounded-full hover:bg-white/70 transition-colors"
                        style={{backdropFilter: "blur(8px)"}}
                        onClick={handleModalClose}
                    >
                        <svg className="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2}
                                  d="M6 18L18 6M6 6l12 12"/>
                        </svg>
                    </button>

                    {previewType === "image" ? (
                        <img src={previewContent} className="w-full h-auto max-h-[80vh] object-contain"
                             alt="enlarged preview"/>
                    ) : (
                        <div className="p-6">
                            <pre className="text-sm text-gray-600 whitespace-pre-wrap font-mono">{previewContent}</pre>
                        </div>
                    )}
                </div>
            </div>
        );
    };

    return (
        <div
            className="relative cursor-pointer group w-full h-full shrink-0"
            onClick={onToggleSelection}
        >
            <div className="absolute inset-0 overflow-hidden border-1 transition-all w-full h-full">
                {renderPreview()}
                {renderModal()}

                <div
                    className="absolute bottom-0 left-0 right-0 h-1/3 bg-gradient-to-t from-black/80 via-black/50 to-transparent transform transition-transform duration-300 translate-y-full group-hover:translate-y-0">
                    <div className="absolute bottom-0 left-0 right-0 p-2 text-white space-y-0.5">
                        <p className="text-xs font-medium truncate">{file.name}</p>
                        <p className="text-xs">{formatFileSize(file.sizeInBytes)}</p>
                        <p className="text-xs">{file.modifiedTime}</p>
                    </div>
                </div>
            </div>
        </div>
    );
}