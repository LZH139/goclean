import React, {useState} from "react";
import {Card, CardContent} from "@/components/ui/card";
import {Button} from "@/components/ui/button";
import {ScrollArea, ScrollBar} from "@/components/ui/scroll-area";
import {ChevronDown, Trash2, File, Video} from "lucide-react";
import {cn} from "@/lib/utils";

const identicalFileGroups = [
    {
        id: 1,
        type: "image",
        files: [
            {
                name: "vacation-photo.jpg",
                size: "2.4 MB",
                modified: "2024-03-15",
                path: "/Users/me/Pictures/Vacation/vacation-photo.jpg",
                preview: "https://via.placeholder.com/150",
            },
            {
                name: "copy (1).jpg",
                size: "2.4 MB",
                modified: "2024-03-16",
                path: "/Users/me/Downloads/copy (1).jpg",
                preview: "https://via.placeholder.com/150",
            },
            {
                name: "copy (2).jpg",
                size: "2.4 MB",
                modified: "2024-03-16",
                path: "/Users/me/Downloads/copy (2).jpg",
                preview: "https://via.placeholder.com/150",
            },
            {
                name: "copy (3).jpg",
                size: "2.4 MB",
                modified: "2024-03-16",
                path: "/Users/me/Downloads/copy (3).jpg",
                preview: "https://via.placeholder.com/150",
            },
            {
                name: "copy (4).jpg",
                size: "2.4 MB",
                modified: "2024-03-16",
                path: "/Users/me/Downloads/copy (4).jpg",
                preview: "https://via.placeholder.com/150",
            },
            {
                name: "copy (5).jpg",
                size: "2.4 MB",
                modified: "2024-03-16",
                path: "/Users/me/Downloads/copy (5).jpg",
                preview: "https://via.placeholder.com/150",
            },
        ],
        location: `
/Users/me
├── Pictures
│   └── Vacation
│       └── vacation-photo.jpg
└── Downloads
    └── copy (1).jpg
        `.trim(),
    },
    {
        id: 2,
        type: "document",
        files: [
            {
                name: "report.docx",
                size: "1.2 MB",
                modified: "2024-03-10",
                path: "/Users/me/Documents/report.docx",
                preview: "https://via.placeholder.com/150",
            },
            {
                name: "report-final.docx",
                size: "1.2 MB",
                modified: "2024-03-11",
                path: "/Users/me/Desktop/report-final.docx",
                preview: "https://via.placeholder.com/150",
            },
        ],
        location: `
/Users/me
├── Documents
│   └── report.docx
└── Desktop
    └── report-final.docx
        `.trim(),
    },
    {
        id: 3,
        type: "video",
        files: [
            {
                name: "video.mp4",
                size: "15.6 MB",
                modified: "2024-03-10",
                path: "/Users/me/Videos/video.mp4",
                preview: "https://via.placeholder.com/150",
            },
            {
                name: "video-copy.mp4",
                size: "15.6 MB",
                modified: "2024-03-11",
                path: "/Users/me/Desktop/video-copy.mp4",
                preview: "https://via.placeholder.com/150",
            },
        ],
        location: `
/Users/me
├── Videos
│   └── video.mp4
└── Desktop
    └── video-copy.mp4
        `.trim(),
    },
];

const DirectoryTree = ({location}: { location: string }) => {
    return (
        <div className="text-gray-600 text-xs font-mono whitespace-pre">
            {location || "No location data available"}
        </div>
    );
};

export default function IdenticalFilesPage() {
    const [selectedFiles, setSelectedFiles] = useState<Set<number>>(new Set());
    const [deletedGroups, setDeletedGroups] = useState<Set<number>>(new Set());
    const [expandedGroups, setExpandedGroups] = useState<Set<number>>(new Set());

    const toggleFileSelection = (groupId: number, fileIndex: number) => {
        const newSelected = new Set(selectedFiles);
        const key = groupId * 1000 + fileIndex;
        newSelected.has(key) ? newSelected.delete(key) : newSelected.add(key);
        setSelectedFiles(newSelected);
    };

    const toggleGroupExpansion = (groupId: number) => {
        const newExpanded = new Set(expandedGroups);
        newExpanded.has(groupId) ? newExpanded.delete(groupId) : newExpanded.add(groupId);
        setExpandedGroups(newExpanded);
    };

    const handleDeleteGroup = (groupId: number) => {
        setDeletedGroups(new Set(deletedGroups).add(groupId));
    };

    return (
        <div className="container mx-auto p-6">
            <h1 className="text-3xl font-bold mb-6">Identical Files</h1>

            <div className="space-y-6">
                {identicalFileGroups
                    .filter((group) => !deletedGroups.has(group.id))
                    .map((group) => (
                        <Card key={group.id} className="relative">
                            <Button
                                variant="ghost"
                                size="sm"
                                className="absolute right-4 top-4 z-10 bg-white/90 backdrop-blur-sm hover:bg-red-100 hover:text-red-600 shadow-sm"
                                onClick={() => handleDeleteGroup(group.id)}
                            >
                                <Trash2 className="h-4 w-4"/>
                            </Button>

                            <CardContent className="p-4">
                                <ScrollArea className="w-full whitespace-nowrap pb-4">
                                    <div className="flex w-max gap-4 p-4">
                                        {group.files.map((file, index) => (
                                            <div
                                                key={index}
                                                className="relative w-48 h-48 cursor-pointer group shrink-0"
                                                onClick={() => toggleFileSelection(group.id, index)}
                                            >
                                                <div
                                                    className="absolute inset-0 overflow-hidden rounded-lg border-2 transition-all"
                                                    style={{
                                                        borderColor: selectedFiles.has(group.id * 1000 + index)
                                                            ? "#3b82f6"
                                                            : "transparent",
                                                    }}
                                                >
                                                    {group.type === "image" ? (
                                                        <img
                                                            src={file.preview}
                                                            className="w-full h-full object-cover"
                                                            alt="preview"
                                                        />
                                                    ) : group.type === "video" ? (
                                                        <div
                                                            className="w-full h-full flex flex-col items-center justify-center bg-gray-100">
                                                            <Video className="w-12 h-12 text-gray-400 mb-2"/>
                                                            <span className="text-xs text-gray-600">Video Preview</span>
                                                        </div>
                                                    ) : (
                                                        <div
                                                            className="w-full h-full flex flex-col items-center justify-center bg-gray-100">
                                                            <File className="w-12 h-12 text-gray-400 mb-2"/>
                                                            <span
                                                                className="text-xs text-gray-600">Document Preview</span>
                                                        </div>
                                                    )}

                                                    <div
                                                        className="absolute bottom-0 left-0 right-0 h-1/3 bg-gradient-to-t from-black/80 via-black/50 to-transparent transform transition-transform duration-300 translate-y-full group-hover:translate-y-0">
                                                        <div
                                                            className="absolute bottom-0 left-0 right-0 p-2 text-white space-y-0.5">
                                                            <p className="text-xs font-medium truncate">{file.name}</p>
                                                            <p className="text-xs">{file.size}</p>
                                                            <p className="text-xs">{file.modified}</p>
                                                        </div>
                                                    </div>
                                                </div>
                                            </div>
                                        ))}
                                    </div>
                                    <ScrollBar orientation="horizontal"/>
                                </ScrollArea>

                                <Button
                                    variant="ghost"
                                    className="w-full justify-between mt-2"
                                    onClick={() => toggleGroupExpansion(group.id)}
                                >
                                    <span className="text-sm">File locations</span>
                                    <ChevronDown
                                        className={cn(
                                            "w-4 h-4 transition-transform",
                                            expandedGroups.has(group.id) && "rotate-180"
                                        )}
                                    />
                                </Button>

                                {expandedGroups.has(group.id) && (
                                    <div className="mt-2 p-2 bg-gray-50 rounded-lg border">
                                        <DirectoryTree location={group.location}/>
                                    </div>
                                )}
                            </CardContent>
                        </Card>
                    ))}
            </div>
        </div>
    );
}