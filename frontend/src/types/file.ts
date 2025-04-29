export interface FileGroup {
    id: number
    name: string
    fileInfos: FileInfo[]
}


export interface FileInfo {
    id: number
    name: string
    type: string
    modifiedTime: string
    path: string
    preview: {
        type: string
        data: string
    }
    sizeInBytes: number
}