import {useState, useEffect} from "react";
import {PieChart, Pie, Cell, ResponsiveContainer, Tooltip, Legend} from "recharts";
import {Button} from "@/components/ui/button";
import {Card, CardContent, CardHeader, CardTitle} from "@/components/ui/card";
import {Copy, FileSearch, FileImage, HardDrive, LogOut} from "lucide-react";
import "./Overview.css";
import {useNavigate} from "react-router-dom";
import {COLORS, FileTypeInfo} from "@/types/graph.ts";
import {TooltipProps} from 'recharts';

// Updated file data format
const fileDataGraph = {
    files: 8738,
    size: 15.03,
    sizeInBytes: 16201838694,
    fileInfos: [
        {extension: "mp4", files: 316, size: "6.43 GB", percentage: 40.7, sizeInBytes: 6901108531},
        {extension: "jpg", files: 2461, size: "4.19 GB", percentage: 26.6, sizeInBytes: 4495769600},
        {extension: "mov", files: 5, size: "1.47 GB", percentage: 9.3, sizeInBytes: 1577058304},
        {extension: "zip", files: 99, size: "1.44 GB", percentage: 9.1, sizeInBytes: 1546188226},
        {extension: "png", files: 762, size: "459.40 MB", percentage: 2.8, sizeInBytes: 481713152},
        {extension: "psd", files: 2, size: "376.09 MB", percentage: 2.3, sizeInBytes: 394291200},
        {extension: "docx", files: 292, size: "371.74 MB", percentage: 2.3, sizeInBytes: 389860352},
        {extension: "pdf", files: 197, size: "359.82 MB", percentage: 2.2, sizeInBytes: 377265152},
        {extension: "Others", files: 4603, size: "768.11 MB", percentage: 4.7, sizeInBytes: 805957632},
    ]
};

const CustomTooltip: React.FC<TooltipProps<number, string>> = ({active, payload}) => {
    if (active && payload && payload.length) {
        const data = payload[0].payload;

        return (
            <div className="bg-white rounded-lg shadow-lg border border-gray-200 px-4 py-3 text-sm text-gray-700">
                <p className="font-semibold text-base mb-1">{data.extension}</p>
                <div className="space-y-0.5">
                    <p>
                        <span className="font-medium">Files:</span> {data.files.toLocaleString()}
                    </p>
                    <p>
                        <span className="font-medium">Size:</span> {data.size}
                    </p>
                    <p>
                        <span className="font-medium">Share:</span> {data.percentage}%
                    </p>
                </div>
            </div>
        );
    }
    return null;
};

export default function OverviewPage() {
    const [scanning, setScanning] = useState(false);
    const [progress, setProgress] = useState(0);

    const scanDuration = 2000; // 扫描持续时间（毫秒）

    const navigate = useNavigate();

    const handleScan = () => {
        setScanning(true);
        setProgress(0);
    };

    const handlePieClick = (data: FileTypeInfo) => {
        if (data && data.extension) {
            // 使用 state 传递数据而不是在 URL 中显示
            navigate('/files', {
                state: {
                    extension: data.extension,
                }
            });
        }
    };

    useEffect(() => {
        let timer: number;
        if (scanning) {
            const increment = 100 / (scanDuration / 16); // 每16ms增加的进度（假设60fps）
            timer = window.setInterval(() => {
                setProgress((prev) => {
                    if (prev >= 100) {
                        clearInterval(timer);
                        setScanning(false);
                        return 100;
                    }
                    return prev + increment;
                });
            }, 16);
        }
        return () => clearInterval(timer);
    }, [scanning]);


    // Format the total size with proper unit
    const formattedTotalSize = `${fileDataGraph.size.toFixed(2)} GB`;

    return (
        <div className="container mx-auto p-6">
            <h1 className="text-3xl font-bold mb-6">GoClean</h1>

            <div className="flex flex-col md:flex-row gap-6">
                {/* 左侧 - 文件分布图表 */}
                <Card className="w-full md:w-[70%]">
                    <CardHeader
                        className="flex flex-col space-y-2 sm:flex-row sm:items-center sm:justify-between -mt-2.5">
                        <CardTitle className="text-lg">File Distribution</CardTitle>
                        <div className="text-sm text-gray-600">
                            <span className="mr-4">{fileDataGraph.files.toLocaleString()} files</span>
                            <span>{formattedTotalSize}</span>
                        </div>
                    </CardHeader>
                    <CardContent>
                        <div className="h-[500px] w-full">
                            <ResponsiveContainer width="100%" height="100%" className="no-focus">
                                <PieChart>
                                    <Pie
                                        data={fileDataGraph.fileInfos}
                                        cx="50%"
                                        cy="50%"
                                        labelLine={false}
                                        outerRadius={150}
                                        dataKey="percentage"
                                        nameKey="extension"
                                        label={({name, percentage}) => `${name} ${percentage.toFixed(1)}%`}
                                        onClick={handlePieClick}
                                        isAnimationActive={true}
                                        cursor="pointer"
                                    >
                                        {fileDataGraph.fileInfos.map((_, index) => (
                                            <Cell
                                                key={`cell-${index}`}
                                                fill={COLORS[index % COLORS.length]}
                                                stroke="none"
                                            />
                                        ))}
                                    </Pie>
                                    <Tooltip content={<CustomTooltip/>} cursor={{fill: "transparent"}}/>
                                    <Legend
                                        layout="vertical"
                                        align="right"
                                        verticalAlign="middle"
                                        wrapperStyle={{paddingLeft: 20}}
                                        formatter={(value) => <span className="text-sm">{value}</span>}
                                    />
                                </PieChart>
                            </ResponsiveContainer>
                        </div>
                    </CardContent>
                </Card>

                {/* 右侧 - 操作按钮 */}
                <Card className="w-full md:w-[30%]">
                    <CardHeader>
                        <CardTitle>Actions</CardTitle>
                    </CardHeader>
                    <CardContent className="flex flex-col gap-4">
                        <Button
                            className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100 transition-colors relative overflow-hidden"
                            variant="outline"
                            onClick={handleScan}
                            disabled={scanning}
                        >
                            <FileSearch className="h-5 w-5"/>
                            <span>{scanning ? "Scanning..." : "Scan"}</span>
                            {scanning && (
                                <div
                                    className="absolute inset-0 bg-gray-600 opacity-50"
                                    style={{
                                        width: `${progress}%`,
                                        transition: "width 0.016s linear",
                                    }}
                                />
                            )}
                        </Button>

                        <Button
                            className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                            variant="outline"
                            onClick={() => navigate("/clean-same")}
                        >
                            <Copy className="h-5 w-5"/>
                            <span>Clean same files</span>
                        </Button>

                        <Button
                            className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                            variant="outline"
                            onClick={() => navigate("/clean-similar")}
                        >
                            <FileImage className="h-5 w-5"/>
                            <span>Clean similar images</span>
                        </Button>

                        <Button
                            className="w-full flex items-center justify-start gap-2 h-12 hover:bg-gray-100"
                            variant="outline"
                            onClick={() => navigate("/clean-large")}
                        >
                            <HardDrive className="h-5 w-5"/>
                            <span>Clean large files</span>
                        </Button>

                        <Button
                            className="w-full flex items-center justify-start gap-2 h-12 mt-4 hover:bg-red-600/90"
                            variant="destructive"
                        >
                            <LogOut className="h-5 w-5"/>
                            <span>Exit & Delete</span>
                        </Button>
                    </CardContent>
                </Card>
            </div>
        </div>
    );
}