export interface FileGroup {
    id: number
    name: string
    fileInfos: FileInfo[]
}


export interface FileInfo {
    id: string
    name: string
    type: string
    modifiedTime: string
    path: string
    preview: string
    sizeInBytes: number
}