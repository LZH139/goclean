import {useState, useEffect, useRef} from "react";
import {animate, stagger} from "framer-motion";
import {Card, CardContent} from "@/components/ui/card";
import ActionsCard from "./ActionsCard";
import "./Overview.css";
import {Graph} from "@/types/graph.ts";
import {formatFileSize} from "@/pages/untils/utils.tsx";
import CustomPieChart from "./CustomPieChart";
import {subscribeToScanCompletion} from "@/stores/scanStore.ts";

export default function OverviewPage() {
    const [isLoading, setIsLoading] = useState(true);
    const [errorState, setErrorState] = useState<{ isError: boolean; message: string }>({
        isError: false,
        message: "",
    });
    const [fileData, setFileData] = useState<Graph | null>(null);
    const containerRef = useRef<HTMLDivElement>(null);

    // Fetch stats function to avoid code duplication
    const fetchStats = async () => {
        setIsLoading(true);

        try {
            const response = await fetch("/api/stats");
            if (!response.ok) {
                throw new Error("Failed to fetch file statistics");
            }

            const responseData = await response.json();

            if (responseData.error) {
                setErrorState({isError: true, message: responseData.error});
                setFileData(null);
            } else {
                const data = responseData.data;
                setErrorState({isError: false, message: ""});

                if (Array.isArray(data)) {
                    setFileData(data.length > 0 ? data[0] : null);
                } else {
                    setFileData(data);
                }
            }
        } catch (err) {
            setErrorState({isError: true, message: String(err)});
            setFileData(null);
            console.error("Error fetching stats:", err);
        } finally {
            setIsLoading(false);
        }
    };

    // Fetch data on component mount
    useEffect(() => {
        fetchStats();
    }, []);

    // Subscribe to scan completion events
    useEffect(() => {
        const unsubscribe = subscribeToScanCompletion(async () => {
            console.log("Scan completed, fetching /api/stats to refresh pie chart...");
            await fetchStats();
        });

        return () => {
            console.log("Unsubscribing from scan completion...");
            unsubscribe();
        };
    }, []);

    // Wavy text animation effect for "GoC"
    useEffect(() => {
        if (!containerRef.current) return;

        const wavyElement = containerRef.current.querySelector(".wavy");
        if (!wavyElement) return;

        // Split "GoC" into characters and wrap in spans, keep "lean" static
        const text = "GoC"; // Only animate "GoC"
        wavyElement.innerHTML = text
            .split("")
            .map((char) => `<span class="split-char">${char}</span>`)
            .join("");

        const chars = wavyElement.querySelectorAll(".split-char");
        containerRef.current.style.visibility = "visible";

        const staggerDelay = 0.15;

        animate(
            chars,
            {y: [-10, 10]},
            {
                repeat: Infinity,
                repeatType: "mirror",
                ease: "easeInOut",
                duration: 2,
                delay: stagger(staggerDelay, {
                    startDelay: -staggerDelay * chars.length,
                }),
            }
        );
    }, []);

    return (
        <div className="container mx-auto p-6">
            <div className="wavy-container" ref={containerRef}>
                <h1 className="text-3xl font-bold mb-6">
                    <span className="wavy">GoC</span>lean
                    <style>{`
          .wavy-container {
            display: flex;
            justify-content: flex-start;
            align-items: center;
            width: 100%;
            visibility: hidden;
          }

          .split-char {
            will-change: transform;
            display: inline-block;
          }
        `}</style>
                </h1>
            </div>
            <div className="flex flex-col md:flex-row gap-6">
                <Card className="w-full md:w-[70%] border-none shadow-none">
                    {/* Position relative on the card to establish a positioning context */}
                    <div className="relative w-full h-full">
                        {/* Floating header with absolute positioning */}
                        <div className="absolute left-4 right-4 z-10 -mt-3">
                            <div className="text-sm text-gray-600 flex">
                                {!isLoading && !errorState.isError && fileData ? (
                                    <>
                                        <span className="mr-4">{fileData.files} files</span>
                                        <span>{formatFileSize(fileData.sizeInBytes)}</span>
                                    </>
                                ) : (
                                    <span className="opacity-0">Placeholder</span>
                                )}
                            </div>
                        </div>

                        {/* Content with full height to center the pie chart */}
                        <CardContent className="p-0 h-full">
                            <div className="h-[600px] w-full flex justify-center items-center">
                                {isLoading ? (
                                    <div className="flex items-center justify-center h-full">
                                        <p className="text-gray-500">Loading...</p>
                                    </div>
                                ) : errorState.isError ? (
                                    <div className="flex items-center justify-center h-full">
                                        <p className="text-red-500 font-medium">{errorState.message}</p>
                                    </div>
                                ) : !fileData ? (
                                    <div className="flex items-center justify-center h-full">
                                        <p className="text-gray-500">Please Scan</p>
                                    </div>
                                ) : (
                                    <CustomPieChart data={fileData.fileTypePieData}/>
                                )}
                            </div>
                        </CardContent>
                    </div>
                </Card>
                <ActionsCard/>
            </div>
        </div>
    );
}
