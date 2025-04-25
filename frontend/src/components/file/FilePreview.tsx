import { File, Video } from "lucide-react";
import { formatFileSize } from "@/pages/untils/utils.tsx";
import { FileInfo } from "@/types/file.ts";
import { useState, useEffect } from "react";

interface FilePreviewProps {
    file: FileInfo;
    isSelected: boolean;
    onToggleSelection: () => void;
    onOpenModal?: () => void; // 回调函数，通知父组件打开模态框
}

export function FilePreview({
                                file,
                                isSelected,
                                onToggleSelection,
                                onOpenModal,
                            }: FilePreviewProps) {
    const [previewContent, setPreviewContent] = useState<string | null>(null);
    const [previewType, setPreviewType] = useState<"image" | "text" | null>(null);
    const [error, setError] = useState<boolean>(false);

    useEffect(() => {
        setError(false);
        setPreviewContent(null);
        setPreviewType(null);

        if (!file.preview) {
            setError(true);
            return;
        }

        try {
            const { type, data } = file.preview;

            if (type.startsWith("image")) {
                if (!data) {
                    throw new Error("Invalid image content");
                }
                const base64Prefix = `data:${type};base64,`;
                const imageSrc = base64Prefix + data;
                setPreviewContent(imageSrc);
                setPreviewType("image");
            } else if (type.startsWith("text")) {
                // 将 Base64 解码为字节数组
                const binaryString = atob(data);
                const bytes = new Uint8Array(binaryString.length);
                for (let i = 0; i < binaryString.length; i++) {
                    bytes[i] = binaryString.charCodeAt(i);
                }
                // 使用 TextDecoder 解码为 UTF-8 字符串
                const text = new TextDecoder("utf-8").decode(bytes);
                setPreviewContent(text || "");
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
    }, [file.preview]);

    const renderPreview = () => {
        if (error || !file.preview || !previewType) {
            const Icon = file.type.includes("mp4") ? Video : File;
            return (
                <div className="relative w-full h-full flex flex-col items-center justify-center bg-gray-100">
                    {isSelected && (
                        <div className="absolute inset-0 bg-white/50 backdrop-blur-[1px] z-25" />
                    )}
                    <Icon className="w-12 h-12 text-gray-400 relative z-20" />
                    <span className="text-sm font-medium text-gray-400 tracking-tight relative z-20">
                        {file.type}
                    </span>
                    {isSelected && (
                        <div
                            className="absolute top-2 right-2 p-1 bg-white/50 rounded-full z-30"
                            style={{ backdropFilter: "blur(8px)" }}
                        >
                            <button
                                onClick={(e) => {
                                    e.stopPropagation();
                                    onToggleSelection();
                                }}
                            >
                                <svg className="w-4 h-4 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7" />
                                </svg>
                            </button>
                        </div>
                    )}
                </div>
            );
        } else if (previewType === "image") {
            return (
                <div className="relative w-full h-full">
                    {isSelected && <div className="absolute inset-0 bg-white/50 backdrop-blur-[1px] z-25" />}
                    <img
                        src={previewContent ?? ""}
                        className="w-full h-full object-cover relative z-20"
                        alt="preview"
                    />
                    <button
                        className="absolute top-2 right-2 p-1 bg-white/50 rounded-full hover:bg-white/70 transition-colors z-30"
                        style={{ backdropFilter: "blur(8px)" }}
                        onClick={(e) => {
                            e.stopPropagation();
                            if (isSelected) {
                                onToggleSelection();
                            } else if (onOpenModal) {
                                onOpenModal();
                            }
                        }}
                    >
                        {isSelected ? (
                            <svg className="w-4 h-4 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7" />
                            </svg>
                        ) : (
                            <svg className="w-4 h-4 text-gray-600" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path
                                    strokeLinecap="round"
                                    strokeLinejoin="round"
                                    strokeWidth={2}
                                    d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"
                                />
                            </svg>
                        )}
                    </button>
                </div>
            );
        } else if (previewType === "text") {
            return (
                <div className="relative w-full h-full">
                    {isSelected && <div className="absolute inset-0 bg-white/50 backdrop-blur-[1px] z-25" />}
                    <div className="w-full h-full flex items-center justify-center bg-gray-100 relative z-20">
                        <pre className="text-xs text-gray-600 whitespace-pre-wrap overflow-hidden max-h-full font-mono">
                            {previewContent || ""}
                        </pre>
                    </div>
                    <button
                        className="absolute top-2 right-2 p-1 bg-white/50 rounded-full hover:bg-white/70 transition-colors z-30"
                        style={{ backdropFilter: "blur(8px)" }}
                        onClick={(e) => {
                            e.stopPropagation();
                            if (isSelected) {
                                onToggleSelection();
                            } else if (onOpenModal) {
                                onOpenModal();
                            }
                        }}
                    >
                        {isSelected ? (
                            <svg className="w-4 h-4 text-red-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7" />
                            </svg>
                        ) : (
                            <svg className="w-4 h-4 text-gray-600" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path
                                    strokeLinecap="round"
                                    strokeLinejoin="round"
                                    strokeWidth={2}
                                    d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"
                                />
                            </svg>
                        )}
                    </button>
                </div>
            );
        }
    };

    return (
        <div className="relative cursor-pointer group w-full h-full shrink-0" onClick={onToggleSelection}>
            <div className="absolute inset-0 overflow-hidden border-1 transition-all w-full h-full">
                {renderPreview()}

                <div
                    className="absolute bottom-0 left-0 right-0 h-1/3 bg-gradient-to-t from-black/80 via-black/50 to-transparent transform transition-transform duration-300 translate-y-full group-hover:translate-y-0 z-28"
                >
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