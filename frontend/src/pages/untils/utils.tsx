export function formatFileSize(sizeInBytes: number) {
    const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
    let size = sizeInBytes;
    let unitIndex = 0;

    while (size >= 1024 && unitIndex < units.length - 1) {
        size /= 1024;
        unitIndex++;
    }

    // Round to 1 decimal place for units higher than bytes
    return unitIndex === 0
        ? `${Math.round(size)} ${units[unitIndex]}`
        : `${Math.round(size * 10) / 10} ${units[unitIndex]}`;
}