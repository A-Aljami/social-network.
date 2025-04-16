"use client";
import React, { useState } from "react";
import Link from "next/link";

interface Group {
    id: string;
    name: string;
    description: string;
    memberCount: number;
}

export default function Groups() {
    const [groups, setGroups] = useState<Group[]>([
        {
            id: "1",
            name: "Technology Enthusiasts",
            description: "A group for discussing latest tech trends",
            memberCount: 156
        },
        {
            id: "2", 
            name: "Book Club",
            description: "Share and discuss your favorite books",
            memberCount: 89
        }
    ]);

    return (
        <div className="min-h-screen bg-gray-50">
            <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
                {/* Header Section */}
                <div className="bg-white rounded-lg shadow-sm p-6 mb-8">
                    <div className="flex justify-between items-center">
                        <div>
                            <h1 className="text-3xl font-bold text-gray-900">Groups</h1>
                            <p className="text-gray-500 mt-1">Discover and join communities</p>
                        </div>
                        <button className="px-6 py-3 bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 transition-colors duration-200 shadow-sm hover:shadow-md font-medium">
                            Create New Group
                        </button>
                    </div>
                </div>

                {/* Groups Grid */}
                <div className="grid gap-8 md:grid-cols-2 lg:grid-cols-3">
                    {groups.map((group) => (
                        <div 
                            key={group.id}
                            className="bg-white rounded-lg shadow-sm p-6 hover:shadow-md transition-all duration-200"
                        >
                            <div className="flex items-center mb-4">
                                <div className="w-12 h-12 bg-indigo-100 rounded-full flex items-center justify-center text-indigo-600 font-semibold text-xl">
                                    {group.name.charAt(0)}
                                </div>
                                <div className="ml-4">
                                    <h2 className="text-xl font-semibold text-gray-900">
                                        {group.name}
                                    </h2>
                                    <p className="text-sm text-gray-500">
                                        {group.memberCount} members
                                    </p>
                                </div>
                            </div>
                            <p className="text-gray-600 mb-6 line-clamp-2">
                                {group.description}
                            </p>
                            <div className="flex justify-end">
                                <Link
                                    href={`/group/${group.id}`}
                                    className="px-6 py-2 bg-indigo-50 text-indigo-600 rounded-lg hover:bg-indigo-100 transition-colors duration-200 font-medium text-sm"
                                >
                                    View Group
                                </Link>
                            </div>
                        </div>
                    ))}
                </div>
            </div>
        </div>
    );
}