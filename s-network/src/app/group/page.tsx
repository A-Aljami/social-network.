"use client";
import React, { useState, useEffect } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Loader2 } from "../components/icons";

interface Group {
    id: number;
    title: string;
    description: string;
    member_count: number;
    creator_id: number;
    created_at: string;
}

export default function Groups() {
    const router = useRouter();
    const [groups, setGroups] = useState<Group[]>([]);
    const [isLoading, setIsLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [showCreateModal, setShowCreateModal] = useState(false);
    const [newGroup, setNewGroup] = useState({
        title: "",
        description: ""
    });

    // Fetch groups from the API
    useEffect(() => {
        const fetchGroups = async () => {
            try {
                const response = await fetch("http://localhost:8080/api/group", {
                    credentials: "include",
                });
                
                if (!response.ok) {
                    throw new Error(`HTTP error! Status: ${response.status}`);
                }
                
                const data = await response.json();
                // Ensure data is an array, even if API returns null
                setGroups(Array.isArray(data) ? data : []);
                setIsLoading(false);
            } catch (err) {
                console.error("Failed to fetch groups:", err);
                setError("Failed to load groups. Please try again later.");
                setIsLoading(false);
            }
        };

        fetchGroups();
    }, []);

    const handleCreateGroup = async (e: React.FormEvent) => {
        e.preventDefault();
        
        if (!newGroup.title.trim()) {
            setError("Group title is required");
            return;
        }
        
        try {
            setIsLoading(true);
            const response = await fetch("http://localhost:8080/api/group", {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
                credentials: "include",
                body: JSON.stringify(newGroup),
            });
            
            if (!response.ok) {
                throw new Error(`HTTP error! Status: ${response.status}`);
            }
            
            const createdGroup = await response.json();
            
            // Add the new group to the list
            setGroups(prev => [createdGroup, ...prev]);
            
            // Close the modal and reset form
            setShowCreateModal(false);
            setNewGroup({ title: "", description: "" });
            setError(null);
        } catch (err) {
            console.error("Failed to create group:", err);
            setError("Failed to create group. Please try again.");
        } finally {
            setIsLoading(false);
        }
    };

    const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
        const { name, value } = e.target;
        setNewGroup(prev => ({ ...prev, [name]: value }));
    };

    if (isLoading && groups.length === 0) {
        return (
            <div className="min-h-screen flex items-center justify-center">
                <Loader2 className="h-8 w-8 animate-spin text-gray-500" />
            </div>
        );
    }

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
                        <button 
                            onClick={() => setShowCreateModal(true)}
                            className="px-6 py-3 bg-indigo-600 text-white rounded-lg hover:bg-indigo-700 transition-colors duration-200 shadow-sm hover:shadow-md font-medium"
                        >
                            Create New Group
                        </button>
                    </div>
                </div>

                {error && (
                    <div className="bg-red-100 border border-red-400 text-red-700 px-4 py-3 rounded relative mb-6">
                        {error}
                    </div>
                )}

                {/* Groups Grid */}
                <div className="grid gap-8 md:grid-cols-2 lg:grid-cols-3">
                    {groups.length === 0 ? (
                        <div className="col-span-full text-center py-12">
                            <p className="text-gray-500 text-lg">No groups found. Create your first group!</p>
                        </div>
                    ) : (
                        groups.map((group) => (
                            <div 
                                key={group.id}
                                className="bg-white rounded-lg shadow-sm p-6 hover:shadow-md transition-all duration-200"
                            >
                                <div className="flex items-center mb-4">
                                    <div className="w-12 h-12 bg-indigo-100 rounded-full flex items-center justify-center text-indigo-600 font-semibold text-xl">
                                        {group.title.charAt(0)}
                                    </div>
                                    <div className="ml-4">
                                        <h2 className="text-xl font-semibold text-gray-900">
                                            {group.title}
                                        </h2>
                                        <p className="text-sm text-gray-500">
                                            {group.member_count} members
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
                        ))
                    )}
                </div>
            </div>

            {/* Create Group Modal */}
            {showCreateModal && (
                <div className="fixed inset-0 bg-gray-600 bg-opacity-50 overflow-y-auto h-full w-full flex items-center justify-center z-50">
                    <div className="relative bg-white rounded-lg shadow-xl max-w-md mx-auto p-6 w-full">
                        <h2 className="text-2xl font-bold mb-4">Create New Group</h2>
                        
                        <form onSubmit={handleCreateGroup}>
                            <div className="mb-4">
                                <label htmlFor="title" className="block text-sm font-medium text-gray-700 mb-1">
                                    Group Title *
                                </label>
                                <input
                                    type="text"
                                    id="title"
                                    name="title"
                                    value={newGroup.title}
                                    onChange={handleChange}
                                    placeholder="Enter group title"
                                    className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                                    required
                                />
                            </div>
                            
                            <div className="mb-6">
                                <label htmlFor="description" className="block text-sm font-medium text-gray-700 mb-1">
                                    Description
                                </label>
                                <textarea
                                    id="description"
                                    name="description"
                                    value={newGroup.description}
                                    onChange={handleChange}
                                    placeholder="Describe your group"
                                    rows={4}
                                    className="w-full px-3 py-2 border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-indigo-500"
                                />
                            </div>
                            
                            <div className="flex justify-end space-x-3">
                                <button
                                    type="button"
                                    onClick={() => {
                                        setShowCreateModal(false);
                                        setNewGroup({ title: "", description: "" });
                                        setError(null);
                                    }}
                                    className="px-4 py-2 border border-gray-300 rounded-md text-gray-700 hover:bg-gray-50"
                                >
                                    Cancel
                                </button>
                                <button
                                    type="submit"
                                    className="px-4 py-2 bg-indigo-600 text-white rounded-md hover:bg-indigo-700 focus:outline-none focus:ring-2 focus:ring-indigo-500"
                                    disabled={isLoading}
                                >
                                    {isLoading ? (
                                        <span className="flex items-center">
                                            <Loader2 className="animate-spin h-4 w-4 mr-2" />
                                            Creating...
                                        </span>
                                    ) : (
                                        "Create Group"
                                    )}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}