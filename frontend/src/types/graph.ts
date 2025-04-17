export const COLORS = [
    "#FF6384",
    "#36A2EB",
    "#FFCE56",
    "#4BC0C0",
    "#9966FF",
    "#FF9F40",
    "#C9CBCF",
    "#8AC926",
    "#A0A0A0",
    "#FF99E6",
    "#70B37F",
    "#CC99FF",
    "#FF6666",
    "#99CCFF",
    "#FFCC99",
    "#99FF99",
    "#CCCCFF",
    "#FFB3BA",
    "#B3E6CC",
    "#FFD700",
];


export interface Graph {
    files: number
    size: number
    sizeInBytes: number
    fileTypeInfos: FileTypeInfo[]
}

export interface FileTypeInfo {
    extension: string
    files: number
    size: string
    percentage: number
    sizeInBytes: number
}