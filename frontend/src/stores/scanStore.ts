import {create} from 'zustand';

type ScanStateStore = {
    isScanning: boolean;
    progress: number; // Progress percentage (0-100)
    setScanning: (scanning: boolean) => void;
    setProgress: (progress: number) => void;
    reset: () => void;
};

// Create Zustand store with subscription support
const useScanStateStore = create<ScanStateStore>((set) => ({
    isScanning: false,
    progress: 0,
    setScanning: (scanning) => set({isScanning: scanning}),
    setProgress: (progress) => set({progress}),
    reset: () => set({isScanning: false, progress: 0}),
}));

// Subscription for scan completion
export const subscribeToScanCompletion = (callback: () => void) => {
    return useScanStateStore.subscribe((state, prevState) => {
        if (prevState.isScanning && !state.isScanning) {
            callback();
        }
    });
};

export default useScanStateStore;