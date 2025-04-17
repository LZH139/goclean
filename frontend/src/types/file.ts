export interface FileGroup {
    id: number
    type: string,
    FileInfos: FileInfo[]
}


export interface FileInfo {
    name: string
    modifiedTime: string
    path: string
    preview: string
    sizeInBytes: number
}