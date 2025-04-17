import {File, Video} from "lucide-react";
import {formatFileSize} from "@/pages/untils/utils.tsx";
import {FileInfo} from "@/types/file.ts";

interface FilePreviewProps {
    file: FileInfo;
    type: string;
    isSelected: boolean;
    onToggleSelection: () => void;
}

export function FilePreview({file, type, isSelected, onToggleSelection}: FilePreviewProps) {
    return (
        <div
            className="relative w-48 h-48 cursor-pointer group shrink-0"
            onClick={onToggleSelection}
        >
            <div
                className="absolute inset-0 overflow-hidden rounded-lg border-2 transition-all"
                style={{
                    borderColor: isSelected ? "#ef4444" : "transparent",
                }}
            >
                {type === "image" ? (
                    <img
                        src={file.preview}
                        className="w-full h-full object-cover"
                        alt="preview"
                    />
                ) : type === "video" ? (
                    <div className="w-full h-full flex flex-col items-center justify-center bg-gray-100">
                        <Video className="w-12 h-12 text-gray-400 mb-2"/>
                        <span className="text-xs text-gray-600">Video Preview</span>
                    </div>
                ) : (
                    <div className="w-full h-full flex flex-col items-center justify-center bg-gray-100">
                        <File className="w-12 h-12 text-gray-400 mb-2"/>
                        <span className="text-xs text-gray-600">Document Preview</span>
                    </div>
                )}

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