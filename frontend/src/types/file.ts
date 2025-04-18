export interface FileGroup {
    id: number
    type: string,
    FileInfos: FileInfo[]
}


export interface FileInfo {
    id: number
    name: string
    modifiedTime: string
    path: string
    preview: string
    sizeInBytes: number
}